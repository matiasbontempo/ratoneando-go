package scrapers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"ratoneando/cores/vtex"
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

func TestSearchChainsSeparatesFailuresFromPlacesWithoutBranch(t *testing.T) {
	previous := logger.Logger
	logger.Logger = zerolog.New(io.Discard)
	t.Cleanup(func() { logger.Logger = previous })

	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"productSearch":{"products":[{"productId":"1","productName":"Yerba 1 kg","linkText":"y",
			"items":[{"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":4300,"AvailableQuantity":1}}]}]}]}}}`)
	}))
	t.Cleanup(store.Close)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	t.Cleanup(down.Close)

	in := func(name string) func(string, string) (*vtex.Region, error) {
		return func(string, string) (*vtex.Region, error) { region := vtex.RegionOf(name, "s"); return &region, nil }
	}
	result := searchChains([]chain{
		{source: "works", baseUrl: store.URL, region: in("Córdoba")},
		{source: "nowhere", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { return nil, nil }},
		{source: "down", baseUrl: down.URL, region: in("Córdoba")},
		{source: "lookup", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { return nil, errors.New("x") }},
		{source: "panics", baseUrl: store.URL, region: func(string, string) (*vtex.Region, error) { panic("x") }},
	}, "yerba", "5000")

	if len(result.Products) != 1 || result.Products[0].Source != "works" || result.Products[0].Price != 4300 {
		t.Errorf("unexpected products %+v", result.Products)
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
}
