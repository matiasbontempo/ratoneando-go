package html

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"ratoneando/products"
	"ratoneando/unit"
	"ratoneando/utils/httpclient"
	"ratoneando/utils/logger"
)

const maxAttempts = 2

// retryDelay is the pause before the second attempt. A variable so tests can shorten it.
var retryDelay = 300 * time.Millisecond

// CardsProps describe a store whose search page already has the products written in it.
type CardsProps struct {
	BaseUrl string
	Source  string
	// Path is the search page, with the query already in it.
	Path string
	// Product finds the link of a product. Its group is the id.
	Product *regexp.Regexp
	// Read understands the prices of a card. It returns false when there is none.
	Read func(card Card) (products.ExtendedSchema, bool)
	// Limiter is optional, for the stores that ask for a pause between requests.
	Limiter *Limiter
}

// Card is what people see of a product.
type Card struct {
	Name string
	// Text is everything in it, in order. Each image is ImageMark.
	Text string
}

// ImageMark stands for an image in the text of a card.
const ImageMark = "▣"

// Cards reads the products of a search page. It looks for the links of the products, and the card of each one is what
// is around its link: it doesn't depend on the names of the styles, which change every time a store publishes.
func Cards(props CardsProps) ([]products.Schema, error) {
	label := props.Path + "@" + props.Source

	var page *goquery.Document
	for attempt := 1; ; attempt++ {
		if !props.Limiter.wait() {
			logger.LogError("Too many searches waiting for their turn: " + label)
			return nil, errors.New(props.Source)
		}
		found, err := fetch(props.BaseUrl + props.Path)
		if err == nil {
			page = found
			break
		}
		logger.LogError(fmt.Sprintf("Failed to read the page (%s): %s [attempt %d of %d]", err, label, attempt, maxAttempts))
		if attempt >= maxAttempts || errors.Is(err, httpclient.ErrBusy) {
			return nil, errors.New(props.Source)
		}
		time.Sleep(retryDelay)
	}

	seen := map[string]bool{}
	list := []products.Schema{}
	page.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		path := productPath(link, props.BaseUrl, props.Product)
		if path == "" || seen[path] {
			return
		}
		seen[path] = true

		found, ok := readAround(link, path, props)
		if !ok {
			return
		}
		found.ID = props.Product.FindStringSubmatch(path)[1]
		found.Link = props.BaseUrl + path
		found.Source = props.Source
		list = append(list, unit.CalculateUnitInfo(found))
	})
	if len(seen) > 0 && len(list) == 0 {
		// The page changed. Without this it would look like a store that has nothing.
		logger.LogError(fmt.Sprintf("None of the %d products could be read: %s", len(seen), label))
		return nil, errors.New(props.Source)
	}
	return list, nil
}

func fetch(address string) (*goquery.Document, error) {
	resp, err := httpclient.Client.Get(address)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return goquery.NewDocumentFromReader(resp.Body)
}

// productPath is the address of the product in the store, without what the page adds to follow the clicks.
func productPath(link *goquery.Selection, baseUrl string, product *regexp.Regexp) string {
	address, err := url.Parse(link.AttrOr("href", ""))
	if err != nil {
		return ""
	}
	if base, _ := url.Parse(baseUrl); address.Host != "" && address.Host != base.Host {
		return ""
	}
	if path := address.EscapedPath(); product.MatchString(path) {
		return path
	}
	return ""
}

// readAround goes up from the link until there is a price, without reaching another product.
func readAround(link *goquery.Selection, path string, props CardsProps) (products.ExtendedSchema, bool) {
	for around := link; around.Length() > 0 && !around.Is("body"); around = around.Parent() {
		links := around.Find("a[href]").FilterFunction(func(_ int, other *goquery.Selection) bool {
			return productPath(other, props.BaseUrl, props.Product) != ""
		})
		same := links.FilterFunction(func(_ int, other *goquery.Selection) bool {
			return productPath(other, props.BaseUrl, props.Product) == path
		})
		if links.Length() != same.Length() {
			break
		}

		card := Card{Name: longestText(link.AddSelection(same)), Text: text(around)}
		if found, ok := props.Read(card); ok && card.Name != "" {
			found.Name = card.Name
			found.Image = image(around, card.Name, props.BaseUrl)
			return found, true
		}
	}
	return products.ExtendedSchema{}, false
}

// longestText is the name of the product: what else the links have is the brand or a label.
func longestText(links *goquery.Selection) string {
	name := ""
	consider := func(text string) {
		if text = strings.Join(strings.Fields(text), " "); len(text) > len(name) {
			name = text
		}
	}
	links.Find("*").AddSelection(links).Each(func(_ int, element *goquery.Selection) {
		if element.Is("script, style, noscript") {
			return
		}
		own := ""
		for node := element.Nodes[0].FirstChild; node != nil; node = node.NextSibling {
			if node.Type == html.TextNode {
				own += node.Data
			}
		}
		consider(own)
		if element.Is("img") {
			consider(element.AttrOr("alt", ""))
		}
	})
	return name
}

func text(element *goquery.Selection) string {
	var parts []string
	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			parts = append(parts, strings.Fields(node.Data)...)
			return
		}
		switch node.Data {
		case "script", "style", "noscript":
			return
		case "img":
			parts = append(parts, ImageMark)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(element.Nodes[0])
	return strings.Join(parts, " ")
}

// image is the one of the product. Cards also have the ones of promotions and banks.
func image(card *goquery.Selection, name, baseUrl string) string {
	first, named := "", ""
	card.Find("img").Each(func(_ int, img *goquery.Selection) {
		address := imageUrl(img, baseUrl)
		if address == "" {
			return
		}
		if first == "" {
			first = address
		}
		if named == "" && strings.EqualFold(strings.Join(strings.Fields(img.AttrOr("alt", "")), " "), name) {
			named = address
		}
	})
	if named != "" {
		return named
	}
	return first
}

func imageUrl(img *goquery.Selection, baseUrl string) string {
	for _, attribute := range []string{"src", "data-src", "srcset"} {
		address, _, _ := strings.Cut(strings.TrimSpace(img.AttrOr(attribute, "")), " ")
		parsed, err := url.Parse(address)
		if err != nil || address == "" || parsed.Scheme == "data" {
			continue
		}
		// Next.js serves the images through the store. The original is smaller work for it.
		if original := parsed.Query().Get("url"); strings.HasPrefix(parsed.Path, "/_next/image") && original != "" {
			address = original
		}
		switch {
		case strings.HasPrefix(address, "//"):
			return "https:" + address
		case strings.HasPrefix(address, "/"):
			return baseUrl + address
		case strings.HasPrefix(address, "http"):
			return address
		}
	}
	return ""
}

// Number reads a price as it is written in Spanish: "1.790", "45,2".
func Number(text string) float64 {
	value, _ := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(text, ".", ""), ",", "."), 64)
	return value
}

// Limiter leaves a pause between the requests to a store, for the ones that ask for it in their robots.txt.
type Limiter struct {
	Pause time.Duration
	// Patience is how long a search can wait for its turn.
	Patience time.Duration

	mu   sync.Mutex
	next time.Time
}

// wait returns false, without taking a turn, when there are too many before.
func (l *Limiter) wait() bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	now := time.Now()
	turn := l.next
	if turn.Before(now) {
		turn = now
	}
	if turn.Sub(now) > l.Patience {
		l.mu.Unlock()
		return false
	}
	l.next = turn.Add(l.Pause)
	l.mu.Unlock()
	time.Sleep(time.Until(turn))
	return true
}
