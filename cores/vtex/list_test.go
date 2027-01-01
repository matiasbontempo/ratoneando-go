package vtex

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The price of Carrefour in Córdoba on 2026-12-31. The seller is still "1", as the store answers it.
const listAnswer = `{"data":{
"b7793704000928":{"products":[
 {"productId":"9","productName":"Pack x 2 Yerba","linkText":"pack","items":[{"itemId":"90","ean":"7793704000911","measurementUnit":"un","unitMultiplier":1,"images":[{"imageUrl":"i"}],"sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":8000,"AvailableQuantity":1}}]}]},
 {"productId":"25341","productName":"Yerba mate Playadito suave con palo 1 kg.","linkText":"yerba","items":[
  {"itemId":"1","ean":"1","images":[{"imageUrl":"i"}],"sellers":[]},
  {"itemId":"25341","ean":"7793704000928","measurementUnit":"un","unitMultiplier":1,"images":[{"imageUrl":"i"}],"sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":4300,"ListPrice":4300,"AvailableQuantity":10000}}]}]}]},
"b7790895000997":{"products":[]},
"b7790742363008":{"products":[{"productId":"3","productName":"Leche","linkText":"l","items":[{"itemId":"3","ean":"7790742363008","images":[{"imageUrl":"i"}],"sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":2300,"AvailableQuantity":0}}]}]}]}
}}`

func TestListFindsEachBarcodeInOneRequest(t *testing.T) {
	server, asked := store(t, func(w http.ResponseWriter) { w.Write([]byte(listAnswer)) }, "[]")

	region := RegionOf("Córdoba", "carrefourar0009").Id
	found, err := List(CoreProps{BaseUrl: server.URL, Source: "carrefour", Region: region},
		[]string{"7793704000928", "7790895000997", "7790742363008"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("expected only the one in stock, got %+v", found)
	}

	yerba := found["7793704000928"]
	if yerba.ID != "25341" || yerba.Sku != "25341" || yerba.Price != 4300 || yerba.Barcode != "7793704000928" {
		t.Errorf("unexpected product %+v", yerba)
	}
	// With the store as the seller, the cart would have the price of Buenos Aires.
	if yerba.Seller != "carrefourar0009" {
		t.Errorf("expected the branch as the seller, got %q", yerba.Seller)
	}

	if len(*asked) != 1 {
		t.Fatalf("expected one request, got %d", len(*asked))
	}
	query := (*asked)[0].Query()
	if text := query.Get("query"); strings.Count(text, "productSearch(") != 3 || !strings.Contains(text, `b7790895000997:productSearch(fullText:"7790895000997"`) {
		t.Errorf("unexpected query %s", text)
	}
	if !strings.Contains(query.Get("variables"), region) {
		t.Errorf("the region is missing in %s", query.Get("variables"))
	}
}

func TestListOnlyTakesBarcodes(t *testing.T) {
	if _, err := List(CoreProps{BaseUrl: "http://127.0.0.1:1"}, []string{`779"){x}`}); err == nil {
		t.Fatal("what is not a barcode must not get to the query")
	}
}

func TestListUrlWithoutRegion(t *testing.T) {
	address, err := url.Parse(listUrl([]string{"7793704000928"}, ""))
	if err != nil {
		t.Fatal(err)
	}
	if text := address.Query().Get("query"); strings.Contains(text, "facets") || address.Query().Get("variables") != "{}" {
		t.Errorf("unexpected query %s", text)
	}
}

func TestCartItem(t *testing.T) {
	store := Seller{SellerId: "1"}
	for name, test := range map[string]struct {
		item    Item
		region  string
		barcode string
		seller  string
		step    float64
	}{
		"by unit":        {Item{ItemId: "7", Ean: "7793704000928", MeasurementUnit: "un", UnitMultiplier: 1}, "", "7793704000928", "1", 0},
		"by weight":      {Item{ItemId: "7", Ean: "2022310000004", MeasurementUnit: "kg", UnitMultiplier: 0.5}, "", "", "1", 0.5},
		"own label":      {Item{ItemId: "7", Ean: "2022310000004", MeasurementUnit: "un", UnitMultiplier: 1}, "", "", "1", 0},
		"own, 12 digits": {Item{ItemId: "7", Ean: "0222310000004", MeasurementUnit: "un", UnitMultiplier: 1}, "", "", "1", 0},
		"no barcode":     {Item{ItemId: "7", Ean: "0", UnitMultiplier: 1}, "", "", "1", 0},
		"one branch":     {Item{ItemId: "7", UnitMultiplier: 1}, RegionOf("", "s9").Id, "", "s9", 0},
		"two branches":   {Item{ItemId: "7", UnitMultiplier: 1}, RegionOf("", "s9", "s8").Id, "", "1", 0},
	} {
		got := test.item.cartItem(store, test.region)
		if got.Barcode != test.barcode || got.Seller != test.seller || got.Step != test.step || got.Sku != "7" {
			t.Errorf("%s: unexpected %+v", name, got)
		}
	}
}

// The web app reads these exact field names, next to the ones of the product.
func TestCartItemJSONShape(t *testing.T) {
	server, _ := store(t, func(w http.ResponseWriter) { w.Write([]byte(listAnswer)) }, "[]")
	found, err := List(CoreProps{BaseUrl: server.URL}, []string{"7793704000928"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(found["7793704000928"])
	for _, field := range []string{`"barcode":"7793704000928"`, `"sku":"25341"`, `"seller":"1"`, `"price":4300`} {
		if !strings.Contains(string(encoded), field) {
			t.Errorf("missing %s in %s", field, encoded)
		}
	}
}
