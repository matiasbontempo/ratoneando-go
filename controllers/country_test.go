package controllers

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"ratoneando/config"
	"ratoneando/cores/vtex"
	"ratoneando/products"
	"ratoneando/scrapers"
	"ratoneando/utils/cache"
	"ratoneando/utils/httpclient"
	"ratoneando/utils/logger"
)

func ask(t *testing.T, target, referer string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", NormalizedScraper)
	router.GET("/stores", Stores)
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Referer", referer)
	answer := httptest.NewRecorder()
	router.ServeHTTP(answer, request)
	return answer
}

func TestUnknownCountryAndPostalCodeAbroad(t *testing.T) {
	// No cache and no stores: these have to be answered before reaching them.
	cache.Client = redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	for _, target := range []string{"/?q=arroz&country=xx", "/?q=arroz&country=CO", "/?q=arroz&country=co&cp=5000",
		"/?q=arroz&country=cl&cp=5000", "/?q=arroz&country=uy&cp=5000", "/?q=arroz&country=es&cp=28001"} {
		if answer := ask(t, target, ""); answer.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", target, answer.Code)
		}
	}
}

func TestSeveralWebAddresses(t *testing.T) {
	env, url := config.ENV, config.WEB_URL
	defer func() { config.ENV, config.WEB_URL = env, url }()
	config.ENV = "release"

	for _, tc := range []struct {
		webUrl, referer string
		allowed         bool
	}{
		{"https://ratoneando.ar", "https://ratoneando.ar/", true},
		{"https://ratoneando.ar", "https://ratoneando.org/co", true},
		{"https://ratoneando.ar", "https://www.ratoneando.org/co?q=arroz", true},
		{"https://ratoneando.ar", "", false},
		{"https://ratoneando.ar, https://beta.ratoneando.ar", "https://ratoneando.ar/?q=yerba", true},
		{"https://ratoneando.ar, https://beta.ratoneando.ar", "https://beta.ratoneando.ar/", true},
		{"https://ratoneando.ar, https://beta.ratoneando.ar", "https://example.com/", false},
		{"https://ratoneando.ar,", "https://example.com/", false},
	} {
		config.WEB_URL = tc.webUrl
		if got := isAllowedReferer(tc.referer); got != tc.allowed {
			t.Errorf("%q with %q: expected %v, got %v", tc.referer, tc.webUrl, tc.allowed, got)
		}
	}
}

// cardPages are the stores that are read from their search page, and how each one links its products.
var cardPages = map[string]string{
	"www.jumbo.cl": "/a/p", "www.santaisabel.cl": "/a/p",
	"www.disco.com.uy": "/product/a/7", "www.devoto.com.uy": "/product/a/7", "www.geant.com.uy": "/product/a/7",
}

// riceAt is what any store answers, in the way each one does.
func riceAt(host string, price int) string {
	if link, ok := cardPages[host]; ok {
		return fmt.Sprintf(`<html><body><main><div><a href="%s">Arroz 1 kg</a><p>$ %d</p></div></main></body></html>`, link, price)
	}
	return fmt.Sprintf(`{"data":{"productSearch":{"products":[{"productId":"7","productName":"Arroz 1 kg","linkText":"a",
		"items":[{"images":[{"imageUrl":"i"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":%d,"AvailableQuantity":1}}]}]}]}}}`, price)
}

// The same search in every country. Each one asks only its stores, and the sources are never the same: they are what
// keeps the two histories apart.
func TestCountriesDoNotMix(t *testing.T) {
	previousLogger, previousTransport, previousCache, env := logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV
	logger.Logger = zerolog.New(io.Discard)
	cache.Client = redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	config.ENV = "debug"
	t.Cleanup(func() {
		logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV = previousLogger, previousTransport, previousCache, env
	})

	var mu sync.Mutex
	hosts := map[string]bool{}
	cartagena := ""
	httpclient.Client.Transport = transport(func(r *http.Request) string {
		mu.Lock()
		hosts[r.URL.Host] = true
		if r.URL.Host == "www.megatiendas.co" {
			cartagena = r.URL.Query().Get("variables")
		}
		mu.Unlock()
		return riceAt(r.URL.Host, 100)
	})

	on := func(extra string) { config.EXTRA_STORES = extra }
	t.Cleanup(func() { on("") })

	argentina := "/?q=arroz"
	argentineHosts := "diaonline.supermercadosdia.com.ar www.carrefour.com.ar www.disco.com.ar www.jumbo.com.ar www.masonline.com.ar www.vea.com.ar"
	argentineSources := "carrefour diaonline disco jumbo masonline vea"
	colombia := "/?q=arroz&country=co"

	for _, tc := range []struct{ extra, target, hosts, sources string }{
		{"", argentina, argentineHosts, argentineSources},
		{"", colombia, "www.carulla.com www.jumbocolombia.com www.megatiendas.co", "co-carulla co-jumbo co-megatiendas"},
		{"", "/?q=arroz&country=cl", "www.jumbo.cl www.santaisabel.cl", "cl-jumbo cl-santaisabel"},
		{"", "/?q=arroz&country=uy", "www.devoto.com.uy www.disco.com.uy www.eldorado.com.uy www.geant.com.uy",
			"uy-devoto uy-disco uy-eldorado uy-geant"},
		// All of Spain is optional: with nothing on, nobody is asked.
		{"", "/?q=arroz&country=es", "", ""},
		// What doesn't name a store turns nothing on.
		{"true, olimpica,", colombia, "www.carulla.com www.jumbocolombia.com www.megatiendas.co", "co-carulla co-jumbo co-megatiendas"},
		{"co-olimpica", colombia, "www.carulla.com www.jumbocolombia.com www.megatiendas.co www.olimpica.com",
			"co-carulla co-jumbo co-megatiendas co-olimpica"},
		{" co-mercacentro , co-olimpica", colombia,
			"www.carulla.com www.jumbocolombia.com www.megatiendas.co www.mercacentro.com www.olimpica.com",
			"co-carulla co-jumbo co-megatiendas co-mercacentro co-olimpica"},
		{"co-mercacentro,co-olimpica", argentina, argentineHosts, argentineSources},
		// Off again
		{"", colombia, "www.carulla.com www.jumbocolombia.com www.megatiendas.co", "co-carulla co-jumbo co-megatiendas"},
	} {
		on(tc.extra)
		hosts = map[string]bool{}
		answer := ask(t, tc.target, "")
		var body struct{ Products []products.Schema }
		if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(slices.Sorted(maps.Keys(hosts)), " "); got != tc.hosts {
			t.Errorf("%s with %q asked %s", tc.target, tc.extra, got)
		}
		var sources []string
		for _, product := range body.Products {
			sources = append(sources, product.Source)
		}
		slices.Sort(sources)
		if got := strings.Join(sources, " "); got != tc.sources {
			t.Errorf("%s with %q answered with %s", tc.target, tc.extra, got)
		}
	}

	// Megatiendas shows the prices of this branch, and not the ones it has without any.
	if branch := vtex.RegionOf("", "megatiendaswl101").Id; !strings.Contains(cartagena, branch) {
		t.Errorf("Megatiendas was asked without its branch: %s", cartagena)
	}
}

// Turning a store on or off has to be seen soon, also in a search someone already did.
func TestBrowsersAskAgainWhereStoresAreOptional(t *testing.T) {
	previous := config.RESPONSE_CACHE_EXPIRATION
	config.RESPONSE_CACHE_EXPIRATION = "3600"
	t.Cleanup(func() { config.RESPONSE_CACHE_EXPIRATION = previous })
	for code, expected := range map[string]string{"": "public, max-age=3600", "co": "public, max-age=60"} {
		country, _ := scrapers.CountryFor(code)
		if got := countryCacheControl(country, gin.H{}); got != expected {
			t.Errorf("%q: %s", code, got)
		}
	}
}

// What the web reads to name the stores.
func TestStores(t *testing.T) {
	t.Cleanup(func() { config.EXTRA_STORES = "" })
	for _, tc := range []struct{ extra, target, stores string }{
		{"", "/stores?country=co", `{"stores":["co-carulla","co-jumbo","co-megatiendas"]}`},
		{"co-olimpica", "/stores?country=co", `{"stores":["co-carulla","co-jumbo","co-megatiendas","co-olimpica"]}`},
		{"co-olimpica", "/stores", `{"stores":["carrefour","diaonline","disco","jumbo","masonline","vea"]}`},
		{"", "/stores?country=cl", `{"stores":["cl-jumbo","cl-santaisabel"]}`},
		{"", "/stores?country=uy", `{"stores":["uy-eldorado","uy-disco","uy-devoto","uy-geant"]}`},
		{"", "/stores?country=es", `{"stores":[]}`},
		{"es-froiz,es-aldi", "/stores?country=es", `{"stores":["es-froiz","es-aldi"]}`},
		{"", "/stores?country=xx", `{"error":"Unknown country."}`},
	} {
		config.EXTRA_STORES = tc.extra
		if got := ask(t, tc.target, "").Body.String(); got != tc.stores {
			t.Errorf("%s with %q: %s", tc.target, tc.extra, got)
		}
	}
}
