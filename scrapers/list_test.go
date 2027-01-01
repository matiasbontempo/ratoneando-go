package scrapers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"ratoneando/cores/vtex"
)

// priced answers every barcode it is asked for with the same price, and counts the requests.
func priced(t *testing.T, price int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		var found []string
		for _, part := range strings.Split(r.URL.Query().Get("query"), `fullText:"`)[1:] {
			code := part[:strings.Index(part, `"`)]
			found = append(found, fmt.Sprintf(`"b%s":{"products":[{"productId":"%s","productName":"Algo","linkText":"a","items":[{"itemId":"5","ean":"%s","images":[{"imageUrl":"i"}],"sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":%d,"AvailableQuantity":1}}]}]}]}`, code, code, code, price))
		}
		io.WriteString(w, `{"data":{`+strings.Join(found, ",")+`}}`)
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

func TestPriceListGroupsByStore(t *testing.T) {
	withoutCache(t)
	works, asked := priced(t, 100)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	t.Cleanup(down.Close)

	chains := []chain{
		{source: "works", baseUrl: works.URL, region: fixed("Córdoba", "s")},
		{source: "nowhere", baseUrl: works.URL, region: func(string, string) (*vtex.Region, error) { return nil, nil }},
		{source: "down", baseUrl: down.URL, region: fixed("Córdoba", "s")},
		{source: "lookup", baseUrl: works.URL, region: func(string, string) (*vtex.Region, error) { return nil, errors.New("x") }},
		{source: "panics", baseUrl: works.URL, region: func(string, string) (*vtex.Region, error) { panic("x") }},
	}

	result := priceList(chains, []string{"7790000000001", "7790000000002"}, "5000")
	if len(result.Stores) != 1 || len(result.Stores["works"].Products) != 2 || result.Stores["works"].Branch != "Córdoba" {
		t.Errorf("unexpected stores %+v", result.Stores)
	}
	if got := strings.Join(result.Failed, ","); got != "down,lookup,panics" {
		t.Errorf("unexpected failures %s", got)
	}
	if got := strings.Join(result.Without, ","); got != "nowhere" || result.Cached {
		t.Errorf("unexpected result %+v", result)
	}
	if asked.Load() != 1 {
		t.Errorf("two products must be one request, got %d", asked.Load())
	}

	// Without a postal code nobody has to be asked for a branch.
	result = priceList(chains, []string{"7790000000001"}, "")
	if len(result.Stores) != 4 || len(result.Without) != 0 {
		t.Errorf("unexpected general prices %+v", result)
	}
}

func TestPriceListAsksTenAtATime(t *testing.T) {
	withoutCache(t)
	store, asked := priced(t, 100)

	var barcodes []string
	for i := range MaxListProducts {
		barcodes = append(barcodes, fmt.Sprintf("77900000000%02d", i))
	}
	result := priceList([]chain{{source: "works", baseUrl: store.URL}}, barcodes, "")
	if len(result.Stores["works"].Products) != MaxListProducts || asked.Load() != 3 {
		t.Errorf("expected every product in 3 requests, got %d in %d", len(result.Stores["works"].Products), asked.Load())
	}
}
