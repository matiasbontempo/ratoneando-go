package scrapers

import "ratoneando/products"

// Store is a chain that can be searched. Source is how its products are identified in the responses and in the
// price history.
type Store struct {
	Source string
	Search func(query string) ([]products.Schema, error)
}

// Country is what changes from one place to another. Adding one is adding a file like colombia.go and naming it
// in countries.
type Country struct {
	Code   string
	Stores []Store
	// PostalCodes is true when its stores can be searched by postal code (see regional.go).
	PostalCodes bool
}

// defaultCountry is the one of the requests that name none. Those are all the ones from before there were
// countries, so nothing about it can depend on the code: neither its sources nor its cache keys carry it.
const defaultCountry = "ar"

var countries = map[string]Country{
	defaultCountry: argentina,
	"co":           colombia,
}

var argentina = Country{
	Code:        defaultCountry,
	PostalCodes: true,
	Stores: []Store{
		{"carrefour", Carrefour},
		// {"coto", Coto},
		{"diaonline", DiaOnline},
		{"disco", Disco},
		// {"farmacity", Farmacity}, // disabled: a pharmacy, not part of the supermarket comparison
		{"jumbo", Jumbo},
		{"masonline", MasOnline},
		// {"mercadolibre", MercadoLibre}, // disabled: a marketplace, prices are not comparable
		{"vea", Vea},
	},
}

// CountryFor finds a country by its code. Without one it is Argentina.
func CountryFor(code string) (Country, bool) {
	if code == "" {
		code = defaultCountry
	}
	country, ok := countries[code]
	return country, ok
}

// cacheVersion goes up when the saved answers change shape, so the ones saved before a deploy are not read again
// and expire on their own. 2 added the barcode of each product.
const cacheVersion = "V2:"

// CacheKey is where the answer to a search is kept. The uppercase start is something a query never has.
func (c Country) CacheKey(query string) string {
	if c.Code == defaultCountry {
		return cacheVersion + query
	}
	return "COUNTRY:" + c.Code + ":" + query
}
