package scrapers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"ratoneando/cores/vtex"
	"ratoneando/products"
	"ratoneando/utils/cache"
	"ratoneando/utils/logger"
)

func TestBranchForPicksTheLongestPrefix(t *testing.T) {
	branches := []branch{{"16", "Norte", "n"}, {"1629", "Pilar", "p"}, {"10", "Capital", ""}}

	for postalCode, want := range map[string]string{"1629": "Pilar", "1640": "Norte", "1043": "Capital"} {
		region := branchFor(branches, postalCode)
		if region == nil || region.Name != want {
			t.Errorf("%s: expected %s, got %+v", postalCode, want, region)
		}
	}
	if region := branchFor(branches, "1043"); region.Id != "" {
		t.Errorf("a branch without a seller must use the default prices, got %+v", region)
	}
	if region := branchFor(branches, "9410"); region != nil {
		t.Errorf("expected no branch for 9410, got %+v", region)
	}
}

func TestBranchTablesAreConsistent(t *testing.T) {
	for chain, table := range map[string]struct {
		branches []branch
		prefix   string
	}{
		"jumbo": {jumboBranches, "jumboargentinaj"},
		"disco": {discoBranches, "jumboargentinad"},
		"vea":   {veaBranches, "jumboargentinav"},
	} {
		seen := map[string]bool{}
		for _, b := range table.branches {
			if seen[b.prefix] {
				t.Errorf("%s: prefix %s is repeated", chain, b.prefix)
			}
			seen[b.prefix] = true
			if b.seller != "" && !strings.HasPrefix(b.seller, table.prefix) {
				t.Errorf("%s: seller %s belongs to another chain", chain, b.seller)
			}
			if b.name == "" || len(b.prefix) < 2 || len(b.prefix) > 4 {
				t.Errorf("%s: bad entry %+v", chain, b)
			}
		}
	}
}

func TestEveryActiveChainHasRegionalSearch(t *testing.T) {
	var sources []string
	for _, c := range regionalChains {
		sources = append(sources, c.source)
	}
	want := []string{"carrefour", "diaonline", "disco", "jumbo", "masonline", "vea"}
	if !reflect.DeepEqual(sources, want) {
		t.Fatalf("expected %v, got %v", want, sources)
	}
}

// withoutCache leaves every search to the stores: nothing listens at that address.
func withoutCache(t *testing.T) {
	t.Helper()
	previousLogger, previousCache := logger.Logger, cache.Client
	logger.Logger = zerolog.New(io.Discard)
	cache.Client = redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { logger.Logger, cache.Client = previousLogger, previousCache })
}

func fixed(name, seller string) func(string, string) (*vtex.Region, error) {
	return func(string, string) (*vtex.Region, error) {
		region := vtex.RegionOf(name, seller)
		return &region, nil
	}
}

func TestSearchChainsSeparatesFailuresFromPlacesWithoutBranch(t *testing.T) {
	withoutCache(t)

	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"productSearch":{"products":[
			{"productId":"1","productName":"Yerba 1 kg","linkText":"y","categories":["/Almacén/Yerbas/"],
			 "items":[{"ean":"779","images":[{"imageUrl":"i"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":4300,"AvailableQuantity":1}}]}]},
			{"productId":"2","productName":"Sin stock","linkText":"n","items":[]}]}}}`)
	}))
	t.Cleanup(store.Close)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	t.Cleanup(down.Close)

	result := searchChains([]chain{
		{source: "works", baseUrl: store.URL, region: fixed("Córdoba", "s")},
		{source: "nowhere", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { return nil, nil }},
		{source: "down", baseUrl: down.URL, region: fixed("Córdoba", "s")},
		{source: "lookup", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { return nil, errors.New("x") }},
		{source: "panics", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { panic("x") }},
	}, "yerba", "5000")

	if len(result.Products) != 1 {
		t.Fatalf("unexpected products %+v", result.Products)
	}
	// The category and the barcodes decide what is relevant, so they must get here.
	yerba := result.Products[0]
	if yerba.Source != "works" || yerba.Price != 4300 || yerba.Category != "/Almacén/Yerbas/" || !reflect.DeepEqual(yerba.Barcodes, []string{"779"}) {
		t.Errorf("unexpected product %+v", yerba)
	}
	if want := []string{"down", "lookup", "panics"}; !reflect.DeepEqual(result.Failed, want) {
		t.Errorf("expected %v to have failed, got %v", want, result.Failed)
	}
	if want := []string{"nowhere"}; !reflect.DeepEqual(result.Without, want) {
		t.Errorf("expected %v without a branch, got %v", want, result.Without)
	}
	if want := map[string]string{"works": "Córdoba"}; !reflect.DeepEqual(result.Branches, want) {
		t.Errorf("expected %v, got %v", want, result.Branches)
	}
	if result.Cached {
		t.Error("nothing came from the cache")
	}
}

func TestShelfSurvivesTheCache(t *testing.T) {
	original := shelf{Products: []shelved{{
		Schema:   products.Schema{ID: "1", Source: "vea", Name: "Yerba 1 kg", Price: 4000, Unit: "KG", UnitPrice: 4000},
		Category: "/Almacén/Yerbas/", Barcodes: []string{"779"},
	}}, Time: time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)}

	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var back shelf
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, back) {
		t.Fatalf("expected %+v, got %+v", original, back)
	}
}

func TestShelfKeyIsByRegion(t *testing.T) {
	// 1425 and 1426 are served by the same Jumbo, so they share what it answered.
	if shelfKey("jumbo", *branchFor(jumboBranches, "1425"), "yerba") != shelfKey("jumbo", *branchFor(jumboBranches, "1426"), "yerba") {
		t.Error("two postal codes of the same branch have different keys")
	}
	cordoba := shelfKey("jumbo", *branchFor(jumboBranches, "5000"), "yerba")
	if cordoba == shelfKey("jumbo", *branchFor(jumboBranches, "5500"), "yerba") {
		t.Error("two branches share a key")
	}
	// The general search is cached under the bare query, which never has uppercase letters.
	if strings.ToLower(cordoba) == cordoba {
		t.Errorf("%s could be the key of a general search", cordoba)
	}
}
