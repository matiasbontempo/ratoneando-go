package vtex

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ratoneando/products"
)

// What the stores answered on 2026-12-31, without the products that add nothing.
const searchAnswer = `{"data":{"productSearch":{"products":[
{"productId":"168315","productName":"Queso Cremoso La Paulina 600 G","linkText":"queso-cremoso-la-paulina-1-kg","categories":["/Frescos/Quesos/Quesos Cremosos/","/Frescos/Quesos/","/Frescos/"],"items":[{"ean":"2022310000004","measurementUnit":"kg","images":[{"imageUrl":"https://x/1.jpg"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":9990,"ListPrice":13239,"AvailableQuantity":10000}}]}]},
{"productId":"152791","productName":"Yerba Mate Suave Playadito 1kg","linkText":"yerba-mate-suave-playadito-1kg-2","categories":["/Desayunos y Meriendas/Yerbas/Yerba Común/"],"items":[{"ean":"7793704000928","measurementUnit":"un","images":[{"imageUrl":"https://x/2.jpg"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":3699,"ListPrice":5559,"AvailableQuantity":10000}}]}]},
{"productId":"1753905","productName":"Kit de Asado Premium","linkText":"kit","categories":[],"items":[{"ean":"","measurementUnit":"un","images":[{"imageUrl":"https://x/3.jpg"}],"sellers":[{"sellerDefault":false,"commertialOffer":{"Price":0,"ListPrice":0,"AvailableQuantity":0}},{"sellerDefault":true,"commertialOffer":{"Price":64639.41,"ListPrice":64639.41,"AvailableQuantity":10000}}]}]},
{"productId":"9","productName":"Sin stock","linkText":"x","categories":[],"items":[{"ean":"","measurementUnit":"un","images":[{"imageUrl":"https://x/4.jpg"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":100,"AvailableQuantity":0}}]}]}
]}}}`

const catalogAnswer = `[{"productId":"11610","productName":"Asado Minutero Premium","linkText":"asado-minutero-premium-2","categories":["/Carnes/Carne Vacuna/La Hacienda Premium/","/Carnes/Carne Vacuna/","/Carnes/"],"link":"https://www.jumbo.com.ar/asado-minutero-premium-2/p","ProductData":["{}"],"items":[{"itemId":"8875","ean":"2596856000007","measurementUnit":"kg","unitMultiplier":0.5000,"images":[{"imageUrl":"https://x/1.jpg"}],"sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":37699.0,"ListPrice":3411674.0,"AvailableQuantity":100,"IsAvailable":true}}]}]}]`

// store answers the search and the catalog, and keeps what it was asked.
func store(t *testing.T, search func(http.ResponseWriter), catalog string) (*httptest.Server, *[]*url.URL) {
	t.Helper()
	var asked []*url.URL
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/_v/") {
			search(w)
			return
		}
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte(catalog))
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

func named(list []products.Schema) []products.Schema {
	var out []products.Schema
	for _, product := range list {
		if product.Name != "" {
			out = append(out, product)
		}
	}
	return out
}

func TestSearch(t *testing.T) {
	server, asked := store(t, func(w http.ResponseWriter) { w.Write([]byte(searchAnswer)) }, "[]")

	list, err := Core(CoreProps{BaseUrl: server.URL, Source: "masonline", Query: "yerba mañanita 1kg"})
	if err != nil {
		t.Fatal(err)
	}
	found := named(list)
	if len(found) != 3 {
		t.Fatalf("expected 3 products with stock, got %v", found)
	}

	cheese := found[0]
	if cheese.ID != "168315" || cheese.Price != 9990 || cheese.ListPrice != 13239 || cheese.Source != "masonline" {
		t.Errorf("unexpected product %+v", cheese)
	}
	// It is sold by weight: the price is per kilo and the 600 g are the size of the piece.
	if cheese.Unit != "KG" || cheese.UnitPrice != 9990 {
		t.Errorf("expected $9990 per kilo, got %v per %s", cheese.UnitPrice, cheese.Unit)
	}
	if cheese.Link != server.URL+"/queso-cremoso-la-paulina-1-kg/p" || cheese.Category != "/Frescos/Quesos/Quesos Cremosos/" {
		t.Errorf("unexpected link or category %+v", cheese)
	}
	if yerba := found[1]; yerba.Unit != "KG" || yerba.UnitPrice != 3699 || yerba.Barcodes[0] != "7793704000928" {
		t.Errorf("the size of what is sold by unit comes from the name, got %+v", yerba)
	}
	if kit := found[2]; kit.Price != 64639.41 {
		t.Errorf("expected the price of the seller that has it, got %v", kit.Price)
	}

	if len(*asked) != 1 {
		t.Fatalf("expected one request, got %d", len(*asked))
	}
	var variables struct {
		Q  string
		To int
	}
	if err := json.Unmarshal([]byte((*asked)[0].Query().Get("variables")), &variables); err != nil {
		t.Fatal(err)
	}
	if variables.Q != "yerba mañanita 1kg" || variables.To != 9 {
		t.Errorf("the store must get the words as written, got %+v", variables)
	}
}

func TestTheCatalogAnswersWhenTheSearchFails(t *testing.T) {
	failures := map[string]func(http.ResponseWriter){
		"error of the search": func(w http.ResponseWriter) {
			w.Write([]byte(`{"errors":[{"message":"PersistedQueryNotFound","extensions":{"code":"PERSISTED_QUERY_NOT_FOUND"}}]}`))
		},
		"rejected": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"Forbidden"}`))
		},
		"a web page": func(w http.ResponseWriter) { w.Write([]byte(`<html></html>`)) },
	}
	for name, search := range failures {
		t.Run(name, func(t *testing.T) {
			server, asked := store(t, search, catalogAnswer)

			list, err := Core(CoreProps{BaseUrl: server.URL, Source: "jumbo", Query: "asado"})
			if err != nil {
				t.Fatal(err)
			}
			if len(list) != 1 || list[0].ID != "11610" || list[0].Price != 37699 || list[0].Unit != "KG" || list[0].UnitPrice != 37699 {
				t.Errorf("unexpected products %+v", list)
			}
			if last := (*asked)[len(*asked)-1]; len(*asked) != 2 || last.Query().Get("ft") != "asado" {
				t.Errorf("expected the catalog on the second request, got %v", *asked)
			}
		})
	}
}

func TestCatalogLooksForBarcodesInTheirOwnField(t *testing.T) {
	if got := CatalogUrl("7793704000928"); !strings.HasSuffix(got, "&fq=alternateIds_Ean:7793704000928") {
		t.Errorf("unexpected url %s", got)
	}
	if got := CatalogUrl("yerba%201kg"); !strings.HasSuffix(got, "&ft=yerba%201kg") {
		t.Errorf("unexpected url %s", got)
	}
}
