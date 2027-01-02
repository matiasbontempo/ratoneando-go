package scrapers

import (
	"regexp"
	"time"

	"ratoneando/cores/sitemap"
)

// Spain starts as an opt-in beta. Search routes of many Spanish stores are
// disallowed or blocked. These adapters use only their published product
// sitemaps and public product pages (JSON-LD), with a robots check at runtime.
// Some retailers restrict reuse in their legal notices: see docs/spain.md.
var spain = Country{
	Code: "es",
	Optional: []Store{
		spanish(&sitemap.Catalog{Source: "es-froiz", BaseURL: "https://supermercado.froiz.com", Sitemap: "/sitemap.xml",
			Child: regexp.MustCompile(`^/sitemap-products/\d+$`), Product: regexp.MustCompile(`^/product/(\d+)-[^/]+$`), Pause: time.Second}),
		spanish(&sitemap.Catalog{Source: "es-gadis", BaseURL: "https://www.gadisline.com", Sitemap: "/sitemaps/sitemap_productos.xml",
			Product: regexp.MustCompile(`^/([a-z0-9][a-z0-9-]+)$`), Pause: time.Second}),
		spanish(&sitemap.Catalog{Source: "es-aldi", BaseURL: "https://www.aldi.es", Sitemap: "/sitemaps/.aldi-nord-sitemap-products.xml",
			Product: regexp.MustCompile(`^/producto/[^/]+-(\d+)\.html$`), SizeTextSelector: "[data-testid=tag-sales-unit]", Pause: time.Second}),
		spanish(&sitemap.Catalog{Source: "es-ametller", BaseURL: "https://www.ametllerorigen.com", Sitemap: "/sitemap_index.xml",
			Child: regexp.MustCompile(`^/sitemap_\d+-product\.xml$`), Product: regexp.MustCompile(`^/es/[^/]+/([^/]+)\.html$`), Pause: time.Second}),
	},
}

func spanish(c *sitemap.Catalog) Store { return Store{Source: c.Source, Search: c.Search} }
