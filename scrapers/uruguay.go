package scrapers

import (
	"net/url"
	"regexp"
	"strings"

	"ratoneando/cores/html"
	"ratoneando/cores/vtex"
	"ratoneando/products"
)

// Before adding another store, read its terms and its robots.txt. These are out, and it is for them to decide: the terms
// of Ta-Ta don't allow programs nor copies, and Tienda Inglesa closes its search to programs.
var uruguay = Country{
	Code: "uy",
	Stores: []Store{
		{"uy-eldorado", ElDorado},
		uruguayan("uy-disco", "https://www.disco.com.uy"),
		uruguayan("uy-devoto", "https://www.devoto.com.uy"),
		uruguayan("uy-geant", "https://www.geant.com.uy"),
	},
}

func ElDorado(query string) ([]products.Schema, error) {
	return vtex.Core(vtex.CoreProps{
		Query:   query,
		BaseUrl: "https://www.eldorado.com.uy",
		Source:  "uy-eldorado",
		Locale:  "es-UY",
		Adapt: func(product *products.ExtendedSchema) {
			product.SizeText = uruguayanSize(product.Name)
			if rest, found := strings.CutPrefix(product.Category, "/Comestibles/"); found && rest != "" {
				product.Category = "/" + rest
			}
		},
		SearchOnly: true,
	})
}

var uyProduct = regexp.MustCompile(`^/product/[^/]+/(\d+)$`)

// uruguayan is one of the three stores of the same owner, with the prices of the branch its page opens with.
func uruguayan(source, baseUrl string) Store {
	return Store{Source: source, Search: func(query string) ([]products.Schema, error) {
		return html.Cards(html.CardsProps{
			BaseUrl: baseUrl,
			Source:  source,
			Path:    "/productos/keyword/" + url.PathEscape(query),
			Product: uyProduct,
			Read:    readUruguayan,
		})
	}}
}

var (
	// "$ 289", "$ 1019", "$ 45,2", "$ 620 / kg", and up to what comes before the next one
	uyPrice = regexp.MustCompile(`(?i)\$ ?(\d+(?:\.\d{3})*(?:,\d{1,2})?)(?: ?/ ?(kg|k|lt?|un))?([^$]*)`)

	uySpaces = regexp.MustCompile(`\s+`)

	// "33mx4un", "4unx30m"
	uyGlued = regexp.MustCompile(`(\d ?\p{L}{1,8})x ?(\d)`)

	// "12 rollos", "x 4 un."
	uyUnits  = regexp.MustCompile(`(\d) ?(?:unidades|unidad|unids?|uds?|rollos?|un|u)\b\.?`)
	uyMeters = regexp.MustCompile(`(\d) ?(?:mtrs?|mts?)\b\.?`)
)

// readUruguayan finds the price of a card: the last one, after the crossed out one. The one that has images after it is
// only for the cards of those banks.
func readUruguayan(card html.Card) (products.ExtendedSchema, bool) {
	found := products.ExtendedSchema{SizeText: uruguayanSize(card.Name)}
	for _, match := range uyPrice.FindAllStringSubmatch(card.Text, -1) {
		value := html.Number(match[1])
		if match[2] != "" {
			if strings.HasPrefix(strings.ToLower(match[2]), "k") {
				found.Unit, found.UnitPrice = "KG", value
			}
			continue
		}
		if strings.Contains(match[3], html.ImageMark) && found.Price > 0 {
			continue
		}
		if found.ListPrice == 0 {
			found.ListPrice = value
		}
		found.Price = value
	}
	return found, found.Price > 0
}

func uruguayanSize(name string) string {
	title := strings.TrimSpace(uySpaces.ReplaceAllString(strings.ToLower(name), " "))
	title = uyGlued.ReplaceAllString(title, "$1 x $2")
	title = uyMeters.ReplaceAllString(title, "$1 m")
	return uyUnits.ReplaceAllString(title, "$1 un")
}
