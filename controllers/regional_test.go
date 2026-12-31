package controllers

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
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

func TestValidPostalCode(t *testing.T) {
	for _, good := range []string{"1425", "5000", "9410"} {
		if !validPostalCode(good) {
			t.Errorf("%q should be valid", good)
		}
	}
	for _, bad := range []string{"", "500", "50000", "0500", "c142", "50 0", "5000&", "٥٠"} {
		if validPostalCode(bad) {
			t.Errorf("%q should not be valid", bad)
		}
	}
}

func TestRegionalResponseHasNoHistory(t *testing.T) {
	response := regionalResponse("5000", "yerba", scrapers.RegionalResult{
		Products: []products.Schema{
			{ID: "1", Source: "vea", Name: "Yerba 1 kg", Price: 4000, Unit: "KG", UnitPrice: 4000, Category: "/Almacén/Yerbas/"},
			{ID: "2", Source: "carrefour", Name: "Yerba 500 g", Price: 1500, Unit: "KG", UnitPrice: 3000, Category: "/Almacén/Yerbas/"},
			{ID: "3", Source: "jumbo", Name: "Mate para yerba", Price: 10, Unit: "KG", UnitPrice: 10, Category: "/Hogar/Bazar/"},
			{ID: "4", Source: "jumbo", Name: "Azúcar 1 kg", Price: 10, Unit: "KG", UnitPrice: 10},
		},
		Without: []string{"diaonline"},
	})

	list := response["products"].([]products.Schema)
	// The same rules as the general search: only what matches, what is something else for last.
	if len(list) != 3 || list[0].ID != "2" || list[1].ID != "1" || list[2].ID != "3" || !list[2].Related {
		t.Fatalf("unexpected products %+v", list)
	}
	for _, product := range list {
		if product.History != nil {
			t.Errorf("a regional price must not carry the general history: %+v", product)
		}
	}
	if response["postalCode"] != "5000" {
		t.Errorf("unexpected postal code %v", response["postalCode"])
	}
}

// The history is stored without a region. If the regional path ever wrote to it, a price from
// Córdoba would show up as a drop for everyone.
func TestRegionalSearchDoesNotUseTheHistory(t *testing.T) {
	source, err := os.ReadFile("regional.go")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`ratoneando/history|history\.`).Match(source) {
		t.Fatal("regional.go uses the price history")
	}
}

type transport func(*http.Request) string

func (answer transport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer(r))), Request: r}, nil
}

// A whole search for Córdoba, with the stores replaced by one that answers like VTEX.
func TestSearchByPostalCode(t *testing.T) {
	config.ENV = "debug"
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", NormalizedScraper)

	previousLogger, previousTransport, previousCache := logger.Logger, httpclient.Client.Transport, cache.Client
	logger.Logger = zerolog.New(io.Discard)
	// Nothing listens there: every search goes to the stores.
	cache.Client = redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() {
		logger.Logger, httpclient.Client.Transport, cache.Client = previousLogger, previousTransport, previousCache
	})

	httpclient.Client.Transport = transport(func(r *http.Request) string {
		if r.URL.Path == "/api/checkout/pub/regions" {
			switch r.URL.Host {
			case "www.carrefour.com.ar":
				return `[{"sellers":[{"id":"carrefourar0009","name":"Hiper Córdoba Colón"},{"id":"carrefourar0042","name":"Hiper Merlo"}]}]`
			case "www.masonline.com.ar":
				return `[{"sellers":[{"id":"masonlineprod0008","name":"masonlineprod0008"}]}]`
			}
			return `[{"id":"U1cj","sellers":[]}]`
		}

		want := map[string]string{
			"www.carrefour.com.ar": "carrefourar0009",
			"www.jumbo.com.ar":     "jumboargentinaj451nuevocentro",
			"www.disco.com.ar":     "jumboargentinad028",
			"www.vea.com.ar":       "jumboargentinav700cordoba700",
		}[r.URL.Host]
		if want == "" || !strings.Contains(r.URL.Query().Get("variables"), `"`+vtex.RegionOf("", want).Id+`"`) {
			t.Errorf("unexpected search %s", r.URL)
		}
		return `{"data":{"productSearch":{"products":[{"productId":"7","productName":"Yerba 1 kg","linkText":"y",
			"items":[{"images":[{"imageUrl":"i"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":4300,"AvailableQuantity":1}}]}]}]}}}`
	})

	response := get(router, "/?q=yerba&cp=5000", "")
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body)
	}
	if got := response.Header().Get("Cache-Control"); got != "public, max-age="+config.RESPONSE_CACHE_EXPIRATION {
		t.Errorf("unexpected Cache-Control %q", got)
	}
	var body struct {
		Products            []products.Schema
		FailedScrapers      []string
		StoresWithoutBranch []string
		Branches            map[string]string
		PostalCode          string
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Products) != 4 || len(body.FailedScrapers) != 0 || body.PostalCode != "5000" {
		t.Errorf("unexpected body %+v", body)
	}
	// Día sells nothing online there, and Más Online only answered with a branch it gives everyone.
	if want := []string{"diaonline", "masonline"}; !reflect.DeepEqual(body.StoresWithoutBranch, want) {
		t.Errorf("expected %v without a branch, got %v", want, body.StoresWithoutBranch)
	}
	if body.Branches["carrefour"] != "Hiper Córdoba Colón" || body.Branches["vea"] != "Córdoba" {
		t.Errorf("unexpected branches %v", body.Branches)
	}

	if code := get(router, "/?q=yerba&cp=cordoba", "").Code; code != http.StatusBadRequest {
		t.Errorf("a bad postal code should be a 400, got %d", code)
	}
}
