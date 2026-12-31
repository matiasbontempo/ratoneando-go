package vtex

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func serveBody(t *testing.T, body string, seen func(*http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen(r)
		}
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
	server := serveBody(t, `[{"id":"x","sellers":[
		{"id":"shared1","name":"Hiper Merlo"},
		{"id":"local2","name":"Hiper Salta"},
		{"id":"local1","name":"local1"}]}]`, func(r *http.Request) {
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
		// Always in the same order: the region is part of the cache key.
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
			region, err := ResolveRegion(serveBody(t, body, nil).URL, "9410", []string{"shared1"})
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

func TestSearchInARegion(t *testing.T) {
	region := RegionOf("Córdoba", "carrefourar0009")
	server, asked := store(t, func(w http.ResponseWriter) { w.Write([]byte(searchAnswer)) }, "[]")

	if _, err := Core(CoreProps{BaseUrl: server.URL, Source: "carrefour", Query: "yerba 100%", Region: region.Id}); err != nil {
		t.Fatal(err)
	}

	params := (*asked)[0].Query()
	if !strings.Contains(params.Get("query"), "selectedFacets:$facets") {
		t.Errorf("the query does not use the region: %s", params.Get("query"))
	}
	var variables struct {
		Q      string
		Facets []map[string]string
	}
	if err := json.Unmarshal([]byte(params.Get("variables")), &variables); err != nil {
		t.Fatal(err)
	}
	if variables.Q != "yerba 100%" || len(variables.Facets) != 1 ||
		variables.Facets[0]["key"] != "region-id" || variables.Facets[0]["value"] != region.Id {
		t.Errorf("unexpected variables %+v", variables)
	}
}

// The catalog only has the default prices. Using it as the second attempt would show them as local.
func TestARegionalSearchNeverFallsBackToTheCatalog(t *testing.T) {
	server, asked := store(t, func(w http.ResponseWriter) {
		w.Write([]byte(`{"data":{"productSearch":null},"errors":[{"message":"status code 504"}]}`))
	}, catalogAnswer)

	list, err := Core(CoreProps{BaseUrl: server.URL, Source: "vea", Query: "asado", Region: "x"})
	if err == nil || len(list) != 0 {
		t.Fatalf("expected a failure, got %v, %v", list, err)
	}
	for _, url := range *asked {
		if !strings.HasPrefix(url.Path, "/_v/") {
			t.Errorf("asked the catalog: %s", url)
		}
	}
}
