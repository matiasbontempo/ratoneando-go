package scrapers

import (
	"slices"
	"strings"

	"ratoneando/config"
	"ratoneando/products"
)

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
	// Optional are the ones that are only asked when EXTRA_STORES names them.
	Optional []Store
	// PostalCodes is true when its stores can be searched by postal code (see regional.go).
	PostalCodes bool
}

// defaultCountry is the one of the requests that name none. Those are all the ones from before there were
// countries, so nothing about it can depend on the code: neither its sources nor its cache keys carry it.
const defaultCountry = "ar"

var countries = map[string]Country{
	defaultCountry: argentina,
	"co":           colombia,
	"cl":           chile,
	"uy":           uruguay,
	"es":           spain,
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
	country.Stores = slices.Concat(country.Stores, country.enabled(config.ExtraStores()))
	return country, ok
}

func (c Country) enabled(sources []string) []Store {
	var stores []Store
	for _, store := range c.Optional {
		if slices.Contains(sources, store.Source) {
			stores = append(stores, store)
		}
	}
	return stores
}

// UnknownExtraStores are the names in EXTRA_STORES that turn nothing on.
func UnknownExtraStores() []string {
	return slices.DeleteFunc(config.ExtraStores(), func(source string) bool {
		for _, country := range countries {
			if len(country.enabled([]string{source})) > 0 {
				return true
			}
		}
		return false
	})
}

// Sources names the stores of a country, in order.
func (c Country) Sources() []string {
	sources := make([]string, len(c.Stores))
	for i, store := range c.Stores {
		sources[i] = store.Source
	}
	return sources
}

// cacheVersion goes up when the saved answers change shape, so the ones saved before a deploy are not read again
// and expire on their own. It has to go up too when a store starts giving the prices of another place.
// 2 added the barcode of each product.
const cacheVersion = "V2:"

// CacheKey is where the answer to a search is kept. The uppercase start is something a query never has.
func (c Country) CacheKey(query string) string {
	if c.Code == defaultCountry {
		return cacheVersion + query
	}
	// An answer with other stores is another answer, whether EXTRA_STORES or a new version changed them: once one is
	// off, its prices are not shown again.
	return "COUNTRY:" + cacheVersion + c.Code + ":" + strings.Join(c.Sources(), "+") + ":" + query
}
