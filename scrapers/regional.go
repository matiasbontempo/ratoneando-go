package scrapers

import (
	"log"
	"sync"

	"ratoneando/cores/vtex"
	"ratoneando/products"
	"ratoneando/utils/logger"
)

// chain is a store that can be searched by postal code.
type chain struct {
	source        string
	baseUrl       string
	pricedPerKilo bool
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
	{source: "disco", baseUrl: "https://www.disco.com.ar", pricedPerKilo: true, region: fromTable(discoBranches)},
	{source: "jumbo", baseUrl: "https://www.jumbo.com.ar", pricedPerKilo: true, region: fromTable(jumboBranches)},
	{source: "masonline", baseUrl: "https://www.masonline.com.ar", region: askTheStore(masonlineShared)},
	{source: "vea", baseUrl: "https://www.vea.com.ar", pricedPerKilo: true, region: fromTable(veaBranches)},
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
}

// SearchRegion searches every chain with the prices of a postal code.
func SearchRegion(query, postalCode string) RegionalResult {
	return searchChains(regionalChains, query, postalCode)
}

func searchChains(chains []chain, query, postalCode string) RegionalResult {
	type answer struct {
		products []products.Schema
		region   *vtex.Region
		failed   bool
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

			found, err := vtex.RegionalCore(vtex.RegionalProps{
				BaseUrl:       store.baseUrl,
				Source:        store.source,
				Query:         query,
				Region:        *region,
				PricedPerKilo: store.pricedPerKilo,
			})
			answers[i] = answer{products: found, region: region, failed: err != nil}
		}(i, store)
	}
	wg.Wait()

	result := RegionalResult{Branches: map[string]string{}}
	for i, got := range answers {
		source := chains[i].source
		switch {
		case got.failed:
			result.Failed = append(result.Failed, source)
		case got.region == nil:
			result.Without = append(result.Without, source)
		default:
			result.Products = append(result.Products, got.products...)
			if got.region.Name != "" {
				result.Branches[source] = got.region.Name
			}
		}
	}
	return result
}
