package scrapers

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"ratoneando/config"
	"ratoneando/cores/vtex"
	"ratoneando/products"
	"ratoneando/utils/cache"
	"ratoneando/utils/flight"
	"ratoneando/utils/logger"
)

// chain is a store that can be searched by postal code.
type chain struct {
	source  string
	baseUrl string
	// region is nil when the chain has no branch for the postal code.
	region func(baseUrl, postalCode string) (*vtex.Region, error)
}

func askTheStore(shared []string) func(string, string) (*vtex.Region, error) {
	return func(baseUrl, postalCode string) (*vtex.Region, error) {
		return vtex.ResolveRegion(baseUrl, postalCode, shared)
	}
}

func fromTable(branches []branch) func(string, string) (*vtex.Region, error) {
	return func(_, postalCode string) (*vtex.Region, error) {
		return branchFor(branches, postalCode), nil
	}
}

var regionalChains = []chain{
	{source: "carrefour", baseUrl: "https://www.carrefour.com.ar", region: askTheStore(carrefourShared)},
	// Día has the same prices everywhere it was checked. The postal code says whether it sells there.
	{source: "diaonline", baseUrl: "https://diaonline.supermercadosdia.com.ar", region: askTheStore(nil)},
	{source: "disco", baseUrl: "https://www.disco.com.ar", region: fromTable(discoBranches)},
	{source: "jumbo", baseUrl: "https://www.jumbo.com.ar", region: fromTable(jumboBranches)},
	{source: "masonline", baseUrl: "https://www.masonline.com.ar", region: askTheStore(masonlineShared)},
	{source: "vea", baseUrl: "https://www.vea.com.ar", region: fromTable(veaBranches)},
}

// shelf is what a chain answered for a search in one region. It is cached by region and not by
// postal code, so every postal code served by the same branches of a chain shares it.
type shelf struct {
	Products []shelved
	Failed   bool // the chain did not answer: remembered only briefly, so it is not asked on every search
	Time     time.Time
}

// shelved keeps the fields that products.Schema leaves out of the public response and that decide
// what is relevant.
type shelved struct {
	products.Schema
	Category string
	Barcodes []string
}

// shelfKey cannot clash with a general search, which starts with the version.
func shelfKey(source string, region vtex.Region, query string) string {
	return "REGION:" + cacheVersion + source + ":" + region.Id + ":" + query
}

func cachedShelf(key string) (shelf, bool) {
	var found shelf
	cached, err := cache.Get(key)
	if err != nil || cached == "" || json.Unmarshal([]byte(cached), &found) != nil {
		return shelf{}, false
	}
	return found, true
}

// look gives what a chain has in a region, from the cache when it is there.
func look(store chain, region vtex.Region, query string) (found shelf, cached bool) {
	key := shelfKey(store.source, region, query)
	if found, ok := cachedShelf(key); ok {
		return found, true
	}
	return shelves.Do(key, func() shelf { return fetchShelf(store, region, query, key) }), false
}

// shelves are the ones being asked now.
var shelves flight.Group[shelf]

// fetchShelf asks the chain, and keeps the answer in the cache.
func fetchShelf(store chain, region vtex.Region, query, key string) shelf {
	list, err := vtex.Core(vtex.CoreProps{
		BaseUrl: store.baseUrl, Source: store.source, Query: query, Region: region.Id,
	})
	found := shelf{Failed: err != nil, Time: time.Now()}
	for _, product := range list {
		if product.Name == "" {
			continue // the core leaves a blank one in place of each product without stock
		}
		found.Products = append(found.Products, shelved{product, product.Category, product.Barcodes})
	}

	expiration := config.REDIS_CACHE_EXPIRATION
	if found.Failed {
		expiration = config.PARTIAL_CACHE_EXPIRATION
	}
	encoded, _ := json.Marshal(found)
	cache.Set(key, string(encoded), expiration)

	return found
}

// RegionalResult is what the stores answered for a postal code.
type RegionalResult struct {
	Products []products.Schema
	Failed   []string
	// Without lists the chains with no known branch there. Their prices are left out instead of
	// showing the ones of Buenos Aires.
	Without []string
	// Branches is the branch or city whose prices each chain gave, where it has a name.
	Branches map[string]string
	// Time is when the oldest of the prices was read.
	Time time.Time
	// Cached is true when no store had to be asked for prices.
	Cached bool
}

// SearchRegion searches every chain with the prices of a postal code.
func SearchRegion(query, postalCode string) RegionalResult {
	return searchChains(regionalChains, query, postalCode)
}

func searchChains(chains []chain, query, postalCode string) RegionalResult {
	type answer struct {
		shelf  shelf
		cached bool
		region *vtex.Region
		failed bool
	}
	answers := make([]answer, len(chains))

	var wg sync.WaitGroup
	for i, store := range chains {
		wg.Add(1)
		go func(i int, store chain) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Recovered from panic in regional search: %v", r)
					answers[i] = answer{failed: true}
				}
			}()

			region, err := store.region(store.baseUrl, postalCode)
			if err != nil {
				logger.LogError("Failed to find the branches of " + store.source + ": " + err.Error())
				answers[i].failed = true
				return
			}
			if region == nil {
				return
			}

			found, cached := look(store, *region, query)
			answers[i] = answer{shelf: found, cached: cached, region: region, failed: found.Failed}
		}(i, store)
	}
	wg.Wait()

	result := RegionalResult{Branches: map[string]string{}, Time: time.Now(), Cached: true}
	for i, got := range answers {
		source := chains[i].source
		if got.region == nil && !got.failed {
			result.Without = append(result.Without, source)
			continue
		}
		result.Cached = result.Cached && got.cached
		if got.failed {
			result.Failed = append(result.Failed, source)
			continue
		}
		for _, product := range got.shelf.Products {
			product.Schema.Category, product.Schema.Barcodes = product.Category, product.Barcodes
			result.Products = append(result.Products, product.Schema)
		}
		if got.region.Name != "" {
			result.Branches[source] = got.region.Name
		}
		if got.shelf.Time.Before(result.Time) {
			result.Time = got.shelf.Time
		}
	}
	return result
}
