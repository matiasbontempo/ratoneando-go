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
	"ratoneando/utils/logger"
)

// MaxListProducts is the longest list that is priced. Each store is asked for ten products at a time, so the longest
// one costs three requests per store, and only for what is not in the cache.
const MaxListProducts = 30

// listed is one product of a list in one store, as it is cached. Each product has its own entry, so lists that have
// it in common share it.
type listed struct {
	Product *products.Schema // nil when the store does not have it
	Time    time.Time
}

// ListStore is what a store has of a list.
type ListStore struct {
	// Products has the barcode of each product as the key. What is missing is what the store does not have.
	Products map[string]products.Schema `json:"products"`
	Branch   string                     `json:"branch,omitempty"`
}

// ListResult is a list priced in every store.
type ListResult struct {
	Stores  map[string]ListStore
	Failed  []string
	Without []string  // the chains with no known branch in the postal code
	Time    time.Time // when the oldest of the prices was read
	Cached  bool      // no store had to be asked
}

func listKey(source string, region vtex.Region, code string) string {
	return "LIST:" + source + ":" + region.Id + ":" + code
}

// fetchList gives what a store has of a list, asking only for what is not in the cache.
func fetchList(store chain, region vtex.Region, barcodes []string) (found map[string]listed, cached bool, err error) {
	// A store that did not answer is left alone for a while, so it is not asked again with every list.
	failedKey := listKey(store.source, region, "FAILED")
	if failed, _ := cache.Get(failedKey); failed != "" {
		return nil, true, errListFailed
	}

	found = map[string]listed{}
	var missing []string
	for _, code := range barcodes {
		var entry listed
		saved, err := cache.Get(listKey(store.source, region, code))
		if err != nil || json.Unmarshal([]byte(saved), &entry) != nil {
			missing = append(missing, code)
			continue
		}
		found[code] = entry
	}

	for start := 0; start < len(missing); start += vtex.MaxListBarcodes {
		batch := missing[start:min(start+vtex.MaxListBarcodes, len(missing))]
		list, err := vtex.List(vtex.CoreProps{BaseUrl: store.baseUrl, Source: store.source, Region: region.Id}, batch)
		if err != nil {
			cache.Set(failedKey, "1", config.PARTIAL_CACHE_EXPIRATION)
			return nil, false, err
		}
		for _, code := range batch {
			entry := listed{Time: time.Now()}
			if product, ok := list[code]; ok {
				entry.Product = &product
			}
			found[code] = entry
			encoded, _ := json.Marshal(entry)
			cache.Set(listKey(store.source, region, code), string(encoded), config.REDIS_CACHE_EXPIRATION)
		}
	}
	return found, len(missing) == 0, nil
}

type listError string

func (e listError) Error() string { return string(e) }

const errListFailed = listError("the store failed a moment ago")

// PriceList looks for the same products in every store. Without a postal code the prices are the default ones.
func PriceList(barcodes []string, postalCode string) ListResult {
	return priceList(regionalChains, barcodes, postalCode)
}

func priceList(chains []chain, barcodes []string, postalCode string) ListResult {
	type answer struct {
		found  map[string]listed
		region *vtex.Region
		cached bool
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
					log.Printf("Recovered from panic in a list: %v", r)
					answers[i] = answer{failed: true}
				}
			}()

			region := &vtex.Region{}
			if postalCode != "" {
				local, err := store.region(store.baseUrl, postalCode)
				if err != nil {
					logger.LogError("Failed to find the branches of " + store.source + ": " + err.Error())
					answers[i].failed = true
					return
				}
				region = local
			}
			if region == nil {
				return
			}

			found, cached, err := fetchList(store, *region, barcodes)
			answers[i] = answer{found: found, region: region, cached: cached, failed: err != nil}
		}(i, store)
	}
	wg.Wait()

	result := ListResult{Stores: map[string]ListStore{}, Time: time.Now(), Cached: true}
	for i, got := range answers {
		source := chains[i].source
		if got.failed {
			result.Failed = append(result.Failed, source)
			result.Cached = result.Cached && got.cached
			continue
		}
		if got.region == nil {
			result.Without = append(result.Without, source)
			continue
		}
		result.Cached = result.Cached && got.cached

		store := ListStore{Products: map[string]products.Schema{}, Branch: got.region.Name}
		for code, entry := range got.found {
			if entry.Product != nil {
				store.Products[code] = *entry.Product
			}
			if entry.Time.Before(result.Time) {
				result.Time = entry.Time
			}
		}
		result.Stores[source] = store
	}
	return result
}
