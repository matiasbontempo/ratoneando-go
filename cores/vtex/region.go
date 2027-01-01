package vtex

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"ratoneando/utils/flight"
	"ratoneando/utils/httpclient"
)

// regionLifetime is how long the stores of a postal code are remembered. They change rarely, and
// remembering them saves one request per store in every regional search.
const regionLifetime = 24 * time.Hour

// Region is the area a regional search looks at.
type Region struct {
	Id   string // the value of the region-id facet, empty for the store's default prices
	Name string // for people: the store or the city whose prices these are
}

// RegionOf builds the region made of just these stores. It is the format VTEX itself answers with.
func RegionOf(name string, sellers ...string) Region {
	return Region{
		Id:   base64.StdEncoding.EncodeToString([]byte("SW#" + strings.Join(sellers, ";"))),
		Name: name,
	}
}

type regionEntry struct {
	region  *Region
	expires time.Time
}

var (
	regionsMu sync.Mutex
	regions   = map[string]regionEntry{}
)

// ResolveRegion asks a VTEX store which of its branches serve a postal code. It returns nil when
// none does.
//
// Some chains answer every postal code, even one they do not serve, with a fixed group of
// branches spread over the country. Those are given in shared and never count as local: without
// this, a place with no branch would be shown another city's prices as its own.
func ResolveRegion(baseUrl, postalCode string, shared []string) (*Region, error) {
	key := baseUrl + "|" + postalCode

	regionsMu.Lock()
	entry, known := regions[key]
	regionsMu.Unlock()
	if known && time.Now().Before(entry.expires) {
		return entry.region, nil
	}

	found := regionLookups.Do(key, func() regionLookup {
		region, err := fetchRegion(baseUrl, postalCode, shared)
		if err == nil {
			regionsMu.Lock()
			regions[key] = regionEntry{region: region, expires: time.Now().Add(regionLifetime)}
			regionsMu.Unlock()
		}
		return regionLookup{region, err}
	})
	return found.region, found.err
}

type regionLookup struct {
	region *Region
	err    error
}

// regionLookups are the ones being asked now.
var regionLookups flight.Group[regionLookup]

func fetchRegion(baseUrl, postalCode string, shared []string) (*Region, error) {
	resp, err := httpclient.Client.Get(baseUrl + "/api/checkout/pub/regions?country=ARG&postalCode=" + postalCode)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("regions answered with status %d", resp.StatusCode)
	}

	var answer []struct {
		Sellers []struct {
			ID   string
			Name string
		}
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, err
	}

	ignored := map[string]bool{}
	for _, seller := range shared {
		ignored[seller] = true
	}

	var sellers []string
	name := ""
	for _, group := range answer {
		for _, seller := range group.Sellers {
			if ignored[seller.ID] {
				continue
			}
			sellers = append(sellers, seller.ID)
			// Some branches only have their code as a name, which says nothing to a person.
			if name == "" && seller.Name != seller.ID {
				name = seller.Name
			}
		}
	}

	// In a fixed order, so the same branches are always the same region and share their cache.
	sort.Strings(sellers)

	var region *Region
	if len(sellers) > 0 {
		found := RegionOf(name, sellers...)
		region = &found
	}

	return region, nil
}

// onlySeller is the seller of a region made of a single one, or nothing when there are several: then there is no way
// to know which of them has each product.
func onlySeller(regionId string) string {
	decoded, err := base64.StdEncoding.DecodeString(regionId)
	if err != nil {
		return ""
	}
	sellers, found := strings.CutPrefix(string(decoded), "SW#")
	if !found || strings.Contains(sellers, ";") {
		return ""
	}
	return sellers
}
