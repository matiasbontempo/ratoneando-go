// Package sitemap finds products through a retailer's public sitemap and reads only
// the structured offer on its product page. It does not call private search APIs.
package sitemap

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/temoto/robotstxt"

	"ratoneando/products"
	"ratoneando/unit"
)

const agent = "Ratoneando"
const maxResults = 6
const maxBody = 16 << 20

// Catalog is one store, with its published sitemap and strict product path.
type Catalog struct {
	BaseURL          string
	Source           string
	Sitemap          string
	Child            *regexp.Regexp // only product sitemaps in an index
	Product          *regexp.Regexp // first capture is a stable product id
	SizeTextSelector string         // optional exact public sales-size label
	Client           *http.Client   // tests can replace transport
	Pause            time.Duration

	gate        sync.Mutex
	next        time.Time
	cooldown    time.Time
	robots      *robotstxt.Group
	robotsUntil time.Time
	pages       []entry
	indexUntil  time.Time
	details     map[string]cached
}

type entry struct{ id, title, url string }
type cached struct {
	product   products.Schema
	until     time.Time
	available bool
}

func (c *Catalog) Search(query string) ([]products.Schema, error) {
	// Never queue many requests against one retailer; the caller can try again
	// after the short partial-result cache expires.
	if !c.gate.TryLock() {
		return nil, errors.New(c.Source)
	}
	defer c.gate.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	if err := c.load(ctx); err != nil {
		if time.Now().After(c.cooldown) {
			c.cooldown = time.Now().Add(time.Minute)
		}
		log.Printf("Spain catalog %s: %v", c.Source, err)
		return nil, errors.New(c.Source)
	}

	// The sitemap gives slugs, not prices. Reuse Ratoneando's own relevance
	// tests before asking for a bounded set of public product pages.
	names := make([]products.Schema, 0, len(c.pages))
	for _, p := range c.pages {
		names = append(names, products.Schema{ID: p.id, Name: p.title, Link: p.url})
	}
	matches := products.MarkRelated(products.Filter(names, query), query)
	slices.SortStableFunc(matches, func(a, b products.Schema) int {
		if a.Related != b.Related {
			if a.Related {
				return 1
			}
			return -1
		}
		// Prefer a product that starts with the requested words on broad searches.
		ap, bp := strings.HasPrefix(strings.ToLower(a.Name), strings.ToLower(query)), strings.HasPrefix(strings.ToLower(b.Name), strings.ToLower(query))
		if ap != bp {
			if ap {
				return -1
			}
			return 1
		}
		return cmp.Compare(len(strings.Fields(a.Name)), len(strings.Fields(b.Name)))
	})
	if len(matches) > maxResults {
		matches = matches[:maxResults]
	}
	out := []products.Schema{}
	failures := 0
	for _, p := range matches {
		if u, ok := c.allowed(p.Link); !ok || !c.robots.Test(u.EscapedPath()) {
			continue
		}
		if v, ok := c.details[p.Link]; ok && time.Now().Before(v.until) {
			if v.available {
				out = append(out, v.product)
			}
			continue
		}
		raw, err := c.get(ctx, p.Link, false)
		if err != nil {
			failures++
			if time.Now().Before(c.cooldown) || ctx.Err() != nil {
				break
			}
			continue
		}
		v, err := c.parse(raw, p.ID, p.Link)
		if err != nil {
			failures++
			continue
		}
		if c.details == nil {
			c.details = map[string]cached{}
		}
		if len(c.details) >= 5000 {
			clear(c.details)
		}
		c.details[p.Link] = v
		if v.available {
			out = append(out, v.product)
		}
	}
	if len(out) == 0 && failures > 0 {
		if time.Now().After(c.cooldown) {
			c.cooldown = time.Now().Add(time.Minute)
		}
		return nil, errors.New(c.Source)
	}
	return out, nil
}

func (c *Catalog) load(ctx context.Context) error {
	now := time.Now()
	if now.Before(c.cooldown) {
		return errors.New("retailer temporarily unavailable")
	}
	if c.robots == nil || !now.Before(c.robotsUntil) {
		raw, err := c.get(ctx, c.BaseURL+"/robots.txt", true)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("<")) {
			return errors.New("unexpected robots response")
		}
		r, err := robotstxt.FromBytes(raw)
		if err != nil {
			return err
		}
		c.robots = r.FindGroup(agent)
		c.robotsUntil = now.Add(12 * time.Hour)
	}
	if len(c.pages) > 0 && now.Before(c.indexUntil) {
		return nil
	}
	var pages []entry
	seen := map[string]bool{}
	read := func(b []byte) error {
		var m struct {
			URLs []struct {
				Loc string `xml:"loc"`
			} `xml:"url"`
		}
		if err := xml.Unmarshal(b, &m); err != nil {
			return err
		}
		for _, x := range m.URLs {
			u, ok := c.allowed(x.Loc)
			if !ok {
				continue
			}
			hit := c.Product.FindStringSubmatch(u.Path)
			if len(hit) < 2 || seen[hit[1]] {
				continue
			}
			id := hit[1]
			seen[id] = true
			slug := strings.TrimSuffix(path.Base(u.Path), ".html")
			if slug == id && strings.Contains(u.Path, "/") && path.Base(path.Dir(u.Path)) != "product" {
				// Ametller puts its code after the slug; Gadis uses the slug itself.
				if strings.HasSuffix(u.Path, "/"+id+".html") {
					slug = path.Base(path.Dir(u.Path))
				}
			}
			slug = strings.TrimPrefix(slug, id+"-")
			slug = strings.TrimSuffix(slug, "-"+id)
			title := strings.ReplaceAll(slug, "-", " ")
			pages = append(pages, entry{id, strings.TrimSpace(title), u.String()})
		}
		return nil
	}
	raw, err := c.get(ctx, c.BaseURL+c.Sitemap, false)
	if err != nil {
		return err
	}
	var idx struct {
		Maps []struct {
			Loc string `xml:"loc"`
		} `xml:"sitemap"`
	}
	if err = xml.Unmarshal(raw, &idx); err != nil {
		return err
	}
	if len(idx.Maps) > 0 {
		n := 0
		for _, x := range idx.Maps {
			u, ok := c.allowed(x.Loc)
			if !ok || c.Child == nil || !c.Child.MatchString(u.Path) {
				continue
			}
			n++
			if n > 8 {
				return errors.New("too many product sitemaps")
			}
			b, e := c.get(ctx, u.String(), false)
			if e != nil {
				return e
			}
			if e = read(b); e != nil {
				return e
			}
		}
	} else if err = read(raw); err != nil {
		return err
	}
	if len(pages) == 0 || len(pages) > 50000 {
		return errors.New("unexpected product sitemap")
	}
	c.pages = pages
	c.indexUntil = time.Now().Add(12 * time.Hour)
	return nil
}

func (c *Catalog) allowed(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	base, _ := url.Parse(c.BaseURL)
	return u, err == nil && u.Scheme == base.Scheme && u.Host == base.Host && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func (c *Catalog) get(ctx context.Context, address string, robots bool) ([]byte, error) {
	u, ok := c.allowed(address)
	if !ok {
		return nil, errors.New("unexpected host or path")
	}
	if !robots && (c.robots == nil || !c.robots.Test(u.EscapedPath())) {
		return nil, errors.New("not allowed by robots.txt")
	}
	if time.Now().Before(c.cooldown) {
		return nil, errors.New("retailer temporarily unavailable")
	}
	if delay := time.Until(c.next); delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.C:
		}
	}
	pause := c.Pause
	if c.robots != nil && c.robots.CrawlDelay > pause {
		pause = c.robots.CrawlDelay
	}
	c.next = time.Now().Add(pause)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", agent+"/1.0 (+https://ratoneando.org/)")
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	cl := *client
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := cl.Do(request)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusUnauthorized {
		c.cooldown = time.Now().Add(time.Hour)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if bytes.Contains(b, []byte("Incapsula incident ID")) || bytes.Contains(b, []byte("cf-chl-")) {
		c.cooldown = time.Now().Add(time.Hour)
		return nil, errors.New("retailer returned a challenge")
	}
	if len(b) > maxBody {
		return nil, errors.New("response too large")
	}
	return b, nil
}

type offer struct {
	Currency     string          `json:"priceCurrency"`
	Price        json.RawMessage `json:"price"`
	Availability string          `json:"availability"`
}
type schemaProduct struct {
	Type     string          `json:"@type"`
	Name     string          `json:"name"`
	SKU      string          `json:"sku"`
	GTIN     string          `json:"gtin"`
	GTIN13   string          `json:"gtin13"`
	Category string          `json:"category"`
	Image    json.RawMessage `json:"image"`
	Offers   offer           `json:"offers"`
	Weight   struct {
		Value float64 `json:"value"`
		Unit  string  `json:"unitText"`
	} `json:"weight"`
}

var clSize = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*cl\b`)
var eanPattern = regexp.MustCompile(`^\d{8,14}$`)

func sizeText(text string) string {
	return clSize.ReplaceAllStringFunc(text, func(m string) string {
		parts := clSize.FindStringSubmatch(m)
		n, _ := strconv.ParseFloat(strings.ReplaceAll(parts[1], ",", "."), 64)
		return strconv.FormatFloat(n*10, 'f', -1, 64) + " ml"
	})
}

func (c *Catalog) parse(body []byte, id, link string) (cached, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return cached{}, err
	}
	var p schemaProduct
	doc.Find("script[type='application/ld+json']").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		var v schemaProduct
		if json.Unmarshal([]byte(s.Text()), &v) == nil && v.Type == "Product" && v.Name != "" {
			p = v
			return false
		}
		return true
	})
	if p.Name == "" {
		return cached{}, errors.New("no public structured product")
	}
	res := cached{until: time.Now().Add(30 * time.Minute)}
	if p.Offers.Currency != "EUR" {
		return cached{}, errors.New("missing EUR offer")
	}
	if p.Offers.Availability != "" && !strings.HasSuffix(p.Offers.Availability, "/InStock") && !strings.HasSuffix(p.Offers.Availability, "/LimitedAvailability") {
		return res, nil
	}
	price, err := strconv.ParseFloat(strings.Trim(string(p.Offers.Price), "\""), 64)
	if err != nil || price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return cached{}, errors.New("invalid offer price")
	}
	var images []string
	var image string
	if json.Unmarshal(p.Image, &images) == nil && len(images) > 0 {
		image = images[0]
	} else {
		_ = json.Unmarshal(p.Image, &image)
	}
	if u, e := url.Parse(image); e != nil || u.Scheme != "https" {
		image = ""
	}
	size := p.Name
	if c.SizeTextSelector != "" {
		if t := strings.TrimSpace(doc.Find(c.SizeTextSelector).First().Text()); t != "" {
			size = t
		}
	}
	if p.Weight.Value > 0 && p.Weight.Unit != "" {
		size = fmt.Sprintf("%g %s", p.Weight.Value, p.Weight.Unit)
	}
	barcode := p.GTIN
	if barcode == "" {
		barcode = p.GTIN13
	}
	if !eanPattern.MatchString(barcode) {
		barcode = ""
	}
	v := products.ExtendedSchema{ID: id, Source: c.Source, Name: p.Name, Price: price, ListPrice: price, Link: link, Image: image, SizeText: sizeText(size), Category: p.Category, CartItem: products.CartItem{Barcode: barcode}}
	res.product = unit.CalculateUnitInfo(v)
	res.available = true
	return res, nil
}
