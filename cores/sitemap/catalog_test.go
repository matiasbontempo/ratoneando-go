package sitemap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestCatalogPublicOnlyAndCache(t *testing.T) {
	var host string
	var hits []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		if !strings.HasPrefix(r.UserAgent(), "Ratoneando/") {
			t.Errorf("missing identification: %q", r.UserAgent())
		}
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /product/9-\nDisallow: /api/\n")
		case "/sitemap.xml":
			fmt.Fprintf(w, `<sitemapindex><sitemap><loc>%s/sitemap-products/1</loc></sitemap><sitemap><loc>%s/private</loc></sitemap></sitemapindex>`, host, host)
		case "/sitemap-products/1":
			fmt.Fprintf(w, `<urlset><url><loc>%s/product/1-arroz-500-g</loc></url><url><loc>%s/product/2-arroz-1-kg</loc></url><url><loc>%s/product/9-arroz-1-kg</loc></url><url><loc>https://example.com/product/3-arroz</loc></url><url><loc>%s/product/4-leche-1-l</loc></url></urlset>`, host, host, host, host)
		case "/product/1-arroz-500-g":
			fmt.Fprint(w, `<html><script type="application/ld+json">{"@type":"Product","name":"Arroz 500 g","offers":{"priceCurrency":"EUR","price":"1.05","availability":"https://schema.org/InStock"},"gtin":"8412345678905"}</script></html>`)
		case "/product/2-arroz-1-kg":
			fmt.Fprint(w, `<html><script type="application/ld+json">{"@type":"Product","name":"Arroz 1 kg","offers":{"priceCurrency":"EUR","price":2.1,"availability":"https://schema.org/OutOfStock"}}</script></html>`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(403)
		}
	}))
	defer server.Close()
	host = server.URL
	c := &Catalog{BaseURL: host, Source: "es-test", Sitemap: "/sitemap.xml", Child: regexp.MustCompile(`^/sitemap-products/\d+$`), Product: regexp.MustCompile(`^/product/(\d+)-[^/]+$`), Client: server.Client()}
	got, err := c.Search("arroz")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if p := got[0]; p.Source != "es-test" || p.ID != "1" || p.Price != 1.05 || p.Unit != "KG" || p.UnitPrice != 2.1 || p.Barcode != "8412345678905" {
		t.Errorf("bad product %+v", p)
	}
	n := len(hits)
	got, err = c.Search("arroz")
	if err != nil || len(got) != 1 || len(hits) != n {
		t.Errorf("cache missed: %v %v %v", got, err, hits)
	}
}

func TestCatalogStopsOnBlock(t *testing.T) {
	hits := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; w.WriteHeader(403) }))
	defer s.Close()
	c := Catalog{BaseURL: s.URL, Source: "es-test", Sitemap: "/sitemap.xml", Product: regexp.MustCompile(`/product/(\d+)`), Client: s.Client()}
	for range 2 {
		if _, err := c.Search("arroz"); err == nil {
			t.Error("expected failure")
		}
	}
	if hits != 1 || time.Until(c.cooldown) < time.Minute {
		t.Errorf("block retried: %d", hits)
	}
}

func TestEuropeanSizeAndCurrency(t *testing.T) {
	c := Catalog{Source: "es-test", SizeTextSelector: "[data-testid=tag-sales-unit]"}
	for _, tc := range []struct {
		name, extra, price, currency, unit string
		unitPrice                          float64
	}{
		{"Agua 75 cl", "", "1.50", "EUR", "LT", 2},
		{"Leche", "<span data-testid='tag-sales-unit'>1 l unidad</span>", "1.03", "EUR", "LT", 1.03},
		{"Pack 6x65ml", "", "3.90", "EUR", "LT", 10},
		{"Arroz 500 g", "", "1.05", "USD", "", 0},
	} {
		body := fmt.Sprintf(`<script type="application/ld+json">{"@type":"Product","name":%q,"offers":{"priceCurrency":%q,"price":%s}}</script>%s`, tc.name, tc.currency, tc.price, tc.extra)
		got, err := c.parse([]byte(body), "1", "https://example.com/product/1")
		if tc.currency != "EUR" {
			if err == nil {
				t.Error("foreign currency accepted")
			}
			continue
		}
		if err != nil || got.product.Unit != tc.unit || got.product.UnitPrice < tc.unitPrice-0.001 || got.product.UnitPrice > tc.unitPrice+0.001 {
			t.Errorf("%s: %+v %v", tc.name, got, err)
		}
	}
}
