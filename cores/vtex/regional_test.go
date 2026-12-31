package vtex

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"

	"ratoneando/utils/logger"
)

func quiet(t *testing.T) {
	t.Helper()
	previous := logger.Logger
	logger.Logger = zerolog.New(io.Discard)
	t.Cleanup(func() { logger.Logger = previous })
}

func serveBody(t *testing.T, status int, body string, seen func(*http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen(r)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestRegionOfUsesTheFormatOfVtex(t *testing.T) {
	// The id Carrefour uses for its Córdoba branch alone.
	if got := RegionOf("Córdoba", "carrefourar0009").Id; got != "U1cjY2FycmVmb3VyYXIwMDA5" {
		t.Fatalf("unexpected region id %q", got)
	}
	raw, _ := base64.StdEncoding.DecodeString(RegionOf("", "a", "b").Id)
	if string(raw) != "SW#a;b" {
		t.Fatalf("unexpected content %q", raw)
	}
}

func TestResolveRegionIgnoresTheSharedBranches(t *testing.T) {
	var calls int32
	server := serveBody(t, 200, `[{"id":"x","sellers":[
		{"id":"shared1","name":"Hiper Merlo"},
		{"id":"local1","name":"local1"},
		{"id":"local2","name":"Hiper Salta"}]}]`, func(r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/api/checkout/pub/regions" || r.URL.Query().Get("postalCode") != "4400" || r.URL.Query().Get("country") != "ARG" {
			t.Errorf("unexpected request %s", r.URL)
		}
	})

	for i := 0; i < 2; i++ {
		region, err := ResolveRegion(server.URL, "4400", []string{"shared1"})
		if err != nil || region == nil {
			t.Fatalf("expected a region, got %v, %v", region, err)
		}
		if *region != RegionOf("Hiper Salta", "local1", "local2") {
			t.Fatalf("unexpected region %+v", *region)
		}
	}
	if calls != 1 {
		t.Fatalf("expected the second lookup to be remembered, the store got %d requests", calls)
	}
}

func TestResolveRegionWithoutLocalBranch(t *testing.T) {
	for name, body := range map[string]string{
		"only shared branches": `[{"id":"x","sellers":[{"id":"shared1","name":"Hiper Merlo"}]}]`,
		"no branches":          `[{"id":"U1cj","sellers":[]}]`,
		"empty":                `[]`,
	} {
		t.Run(name, func(t *testing.T) {
			region, err := ResolveRegion(serveBody(t, 200, body, nil).URL, "9410", []string{"shared1"})
			if err != nil || region != nil {
				t.Fatalf("expected no region and no error, got %v, %v", region, err)
			}
		})
	}
}

func TestResolveRegionFailureIsNotRemembered(t *testing.T) {
	status := http.StatusServiceUnavailable
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, `[{"sellers":[{"id":"local1","name":"Uno"}]}]`)
	}))
	t.Cleanup(server.Close)

	if _, err := ResolveRegion(server.URL, "5000", nil); err == nil {
		t.Fatal("expected an error")
	}
	status = http.StatusOK
	if region, err := ResolveRegion(server.URL, "5000", nil); err != nil || region == nil {
		t.Fatalf("expected the next lookup to work, got %v, %v", region, err)
	}
}

// Shaped like the real answers seen on 2026-12-31.
const regionalBody = `{"data":{"productSearch":{"products":[
	{"productId":"669425","productName":"Yerba mate Playadito con palo 500 g.","linkText":"yerba-500",
	 "priceRange":{"sellingPrice":{"lowPrice":2790}},
	 "items":[{"measurementUnit":"un","images":[{"imageUrl":"https://img/1.jpg"}],
	  "sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":2300,"AvailableQuantity":10000}}]}]},
	{"productId":"2","productName":"Queso 100 Grs","linkText":"queso",
	 "items":[{"measurementUnit":"kg","images":[],
	  "sellers":[{"sellerId":"9","sellerDefault":false,"commertialOffer":{"Price":15999,"AvailableQuantity":3}}]}]},
	{"productId":"3","productName":"Sin stock 1 kg","linkText":"nada",
	 "items":[{"measurementUnit":"un","images":[],
	  "sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":100,"AvailableQuantity":0}}]}]},
	{"productId":"4","productName":"Sin items","linkText":"nada","items":[]}
]}}}`

func TestRegionalCoreReadsThePriceOfTheRegion(t *testing.T) {
	quiet(t)
	region := RegionOf("Córdoba", "carrefourar0009")
	server := serveBody(t, 200, regionalBody, func(r *http.Request) {
		params := r.URL.Query()
		if params.Get("extensions") != "" {
			t.Error("the regional search must not depend on the persisted hash")
		}
		var variables struct {
			Q      string
			Facets []map[string]string
		}
		if err := json.Unmarshal([]byte(params.Get("variables")), &variables); err != nil {
			t.Error(err)
		}
		if variables.Q != "yerba mañanita 100%" {
			t.Errorf("the query arrived as %q", variables.Q)
		}
		if len(variables.Facets) != 1 || variables.Facets[0]["key"] != "region-id" || variables.Facets[0]["value"] != region.Id {
			t.Errorf("unexpected facets %v", variables.Facets)
		}
	})

	found, err := RegionalCore(RegionalProps{
		BaseUrl: server.URL, Source: "carrefour", Query: "yerba mañanita 100%", Region: region, PricedPerKilo: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("expected the two products that can be bought, got %+v", found)
	}

	yerba := found[0]
	if yerba.Price != 2300 || yerba.UnitPrice != 4600 {
		t.Errorf("expected the offer's 2300 and 4600 per kilo, got %v and %v", yerba.Price, yerba.UnitPrice)
	}
	if yerba.Link != server.URL+"/yerba-500/p" || yerba.Image != "https://img/1.jpg" || yerba.Source != "carrefour" {
		t.Errorf("unexpected product %+v", yerba)
	}
	if queso := found[1]; queso.UnitPrice != 15999 {
		t.Errorf("a product priced per kilo got a unit price of %v", queso.UnitPrice)
	}
}

func TestRegionalCoreWithoutRegionAsksForTheDefaultPrices(t *testing.T) {
	quiet(t)
	server := serveBody(t, 200, `{"data":{"productSearch":{"products":[]}}}`, func(r *http.Request) {
		if got := r.URL.Query().Get("variables"); got != `{"facets":[],"q":"leche","to":9}` {
			t.Errorf("unexpected variables %s", got)
		}
	})
	if _, err := RegionalCore(RegionalProps{BaseUrl: server.URL, Source: "vea", Query: "leche"}); err != nil {
		t.Fatal(err)
	}
}

// VTEX sometimes answers 200 with an error and no products. That is a failure, not an empty shelf.
func TestRegionalCoreReportsErrorsInTheAnswer(t *testing.T) {
	quiet(t)
	server := serveBody(t, 200, `{"data":{"productSearch":null},"errors":[{"message":"status code 504"}]}`, nil)
	_, err := RegionalCore(RegionalProps{BaseUrl: server.URL, Source: "vea", Query: "leche"})
	if err == nil || err.Error() != "vea" {
		t.Fatalf("expected the store's name as the error, got %v", err)
	}
}
