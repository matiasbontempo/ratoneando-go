package scrapers

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ratoneando/cores/html"
	"ratoneando/products"
	"ratoneando/unit"
)

// Both stores publish an ai.txt that allows programs to read their catalog, as long as it says where each price is from.
// Before adding another, read its terms and its robots.txt. These are out, and it is for them to decide: Lider closes its
// search to programs, Unimarc and aCuenta reject the request, and the terms of Tottus could not be read.
var chile = Country{
	Code: "cl",
	Stores: []Store{
		chilean("cl-jumbo", "https://www.jumbo.cl", nil),
		// Its robots.txt asks for a second between requests.
		chilean("cl-santaisabel", "https://www.santaisabel.cl", &html.Limiter{Pause: time.Second, Patience: 5 * time.Second}),
	},
}

var clProduct = regexp.MustCompile(`^/([^/]+)/p$`)

func chilean(source, baseUrl string, limiter *html.Limiter) Store {
	return Store{Source: source, Search: func(query string) ([]products.Schema, error) {
		return html.Cards(html.CardsProps{
			BaseUrl: baseUrl,
			Source:  source,
			Path:    "/busqueda?ft=" + url.QueryEscape(query),
			Product: clProduct,
			Read:    readChilean,
			Limiter: limiter,
		})
	}}
}

var (
	// "$1.790", "$1.790 x kg", "$3.145 x 500 g", with the word before it: "Lleva 2 por $2.000", "Paga $990"
	clPrice = regexp.MustCompile(`(?i)(?:(\p{L}+):? )?\$ ?(\d{1,3}(?:\.\d{3})*)(?: ?x ?(?:(\d+(?:,\d+)?) ?)?(kg|g|lt?|ml|cc|un|m)\b)?`)

	// "Pack 6 un. Bebida Coca-Cola Original 350 cc": the size is the one of each
	clPack = regexp.MustCompile(`(?i)^pack (\d{1,2}) un\.? .*?(\d+(?:[.,]\d+)?) ?(l|lt|ml|cc)\b`)

	clMeters = regexp.MustCompile(`(?i)\b(\d+)[.,](\d+) ?m\b`)
)

// What comes before a price that is not for everyone: the one for taking several, and the one of the store's card.
var clPromotions = map[string]bool{"por": true, "x": true, "paga": true, "pagando": true, "ahorra": true, "ahorras": true}

// readChilean finds the price of a card and its price per unit. What the store shows per unit is only for what it takes
// to read the name wrong, because it is rounded: "$12 x m" can be 11.50 or 12.49.
func readChilean(card html.Card) (products.ExtendedSchema, bool) {
	var found products.ExtendedSchema
	var label float64
	var labelUnit string
	promotion := false

	for _, match := range clPrice.FindAllStringSubmatch(card.Text, -1) {
		before, value, size, measure := strings.ToLower(match[1]), html.Number(match[2]), match[3], strings.ToLower(match[4])
		if measure != "" && size == "" {
			// The price per unit goes after the price it is for.
			if !promotion && found.Price > 0 {
				label, labelUnit = value, measure
				break
			}
			continue
		}
		promotion = clPromotions[before]
		if promotion {
			continue
		}
		if found.Price == 0 {
			found.Price, found.ListPrice = value, value
			if size != "" {
				// What goes by weight, with the price of a piece
				found.SizeText = strings.ReplaceAll(size, ",", ".") + " " + measure
			}
		} else if value > found.Price {
			found.ListPrice = value
		}
	}
	if found.Price == 0 {
		return found, false
	}

	if found.SizeText == "" {
		if pack := clPack.FindStringSubmatch(card.Name); pack != nil {
			// The store gets some of these wrong: four bottles of 300 ml as 1.8 litres.
			total := decimal(pack[1]) * decimal(pack[2])
			found.SizeText = strconv.FormatFloat(math.Round(total*1000)/1000, 'f', -1, 64) + " " + pack[3]
			return found, true
		}
		found.SizeText = clMeters.ReplaceAllString(card.Name, "$1 m")
	}
	checkUnit(&found, label, labelUnit)
	return found, true
}

// checkUnit compares what the size in the name gives with the price per unit that the store shows, and keeps the one of
// the store when they say different things.
func checkUnit(found *products.ExtendedSchema, label float64, measure string) {
	if label <= 0 {
		return
	}
	shown := map[string]string{"kg": "KG", "l": "LT", "lt": "LT", "un": "UN", "m": "MT"}[measure]
	if shown == "" {
		return
	}
	named, factor := unit.ExtractUnit(*found)
	if named == shown && math.Abs(found.Price/factor-label) <= math.Max(1, label*0.01) {
		return
	}
	if (named == "KG" || named == "LT") && (shown == "UN" || shown == "MT") {
		return
	}
	found.Unit, found.UnitPrice = shown, label
}
