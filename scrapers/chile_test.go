package scrapers

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ratoneando/cores/html"
	"ratoneando/unit"
)

// Cards as Jumbo and Santa Isabel wrote them on 2027-01-01, with the price per unit worked out by hand.
func TestChileanCards(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		price      float64
		unit       string
		per        float64
	}{
		{"Arroz Banquete Grado 1 1 kg", "$1.790 $1.790 x kg Banquete", 1790, "KG", 1790},
		{"Arroz Cuisine & Co Grado 2 3 kg", "$4.990 $1.663 x kg", 4990, "KG", 1663.33},
		{"Arroz Tucapel Basmati 400 g", "$2.470 $6.175 x kg", 2470, "KG", 6175},
		{"Leche Colun Entera 1 L", "Oferta $1.190 $1.390 $1.190 x lt Agregar", 1190, "LT", 1190},
		{"Huevos Cintazul Grandes Blancos 12 un.", "Oferta $3.190 $4.290 $266 x un Agregar 4.6", 3190, "UN", 265.83},
		// The price per metre is rounded by the store, and the name is not.
		{"Papel Higiénico Confort Doble Hoja Rendiplus 60 m 4 un.", "$2.990 $3.590 $12 x m", 2990, "MT", 12.46},
		{"Papel Higiénico Favorita Lavanda 22 m 40 un.", "$10.990 $11.290 $12 x m", 10990, "MT", 12.49},
		// Nobody pays 2.000 for one: that is for two.
		{"Papel Higiénico Family Care Doble Hoja 22 m 4 un.", "Oferta Lleva 2 por $2.000 $11 x m $1.280 $15 x m", 1280, "MT", 14.55},
		// The price for who has the card of the store
		{"Aceite Maravilla Belmont 900 ml", "$2.290 $2.544 x lt Paga $1.890 $2.100 x lt", 2290, "LT", 2544.44},
		{"Pack 6 un. Bebida Coca-Cola Original 350 cc", "$4.390 $2.090 x lt", 4390, "LT", 2090.48},
		{"Pack 3 un. Bebidas Coca-Cola + Sprite 3 L", "$6.740 $749 x lt", 6740, "LT", 748.89},
		// What the store shows here is not the price of a litre.
		{"Pack 4 un. Bebida Coca-Cola Zero Azúcar Vidrio No Retornable 300 ml", "$4.990 $2.772 x lt", 4990, "LT", 4158.33},
		{"Pack Bebida Coca-Cola Zero 3 L + Sprite Zero 3 L", "$5.490 $915 x lt", 5490, "LT", 915},
		{"Palta Hass Extra Chilena (2 un. Aprox)", "$2.995 x 500 g $5.990 x kg", 2995, "KG", 5990},
		// By weight: the price of the piece, and of the kilo
		{"Tomate Larga Vida granel", "$3.145 x 500 g $6.290 x kg", 3145, "KG", 6290},
		// Without the size in the name, the one of the store
		{"Palta Hass", "$4.990 $4.990 x kg", 4990, "KG", 4990},
		{"Pan de Molde Ideal Blanco", "$2.400 $4.000 x kg", 2400, "KG", 4000},
	} {
		found, ok := readChilean(html.Card{Name: tc.name, Text: tc.text})
		found.Name = tc.name
		got := unit.CalculateUnitInfo(found)
		if !ok || got.Price != tc.price || got.Unit != tc.unit || math.Abs(got.UnitPrice-tc.per) > 0.01 {
			t.Errorf("%s: expected %.2f, %.2f per %s, got %.2f, %.2f per %s", tc.name, tc.price, tc.per, tc.unit,
				got.Price, got.UnitPrice, got.Unit)
		}
	}
	for _, text := range []string{"Agotado", "Lleva 2 por $2.000 $11 x m", "$1.790 x kg", ""} {
		if _, ok := readChilean(html.Card{Name: "Arroz", Text: text}); ok {
			t.Errorf("%q has no price", text)
		}
	}
}

const chileanPage = `<html><body><header><a href="/">Jumbo</a> $0</header><main>
<div><div><a href="/arroz-banquete/p"><img alt="Arroz Banquete Grado 1 1 kg" src="/_next/image?url=https%3A%2F%2Fcdn.cl%2F1.jpg%3Fv%3D2&amp;w=640"></a>
<div><span>$<!-- -->1.790</span><span class="x9">$<!-- -->2.490</span></div><p>$1.790 x kg</p>
<a href="/arroz-banquete/p?ref=search"><p>Banquete</p><p>Arroz Banquete Grado 1 1 kg</p></a><button>Agregar</button></div></div>
<div><div><a href="https://www.otra.cl/algo/p">Otra</a></div></div>
<div><div><a href="/arroz-agotado/p"><p>Arroz Agotado 1 kg</p></a><p>Sin stock</p></div>
<div><a href="/arroz-tucapel/p"><p>Tucapel</p><p>Arroz Tucapel Basmati 400 g</p></a><p>$2.470</p><p>$6.175 x kg</p></div></div>
</main></body></html>`

func TestChileanStore(t *testing.T) {
	asked, status := "", http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path + "?" + r.URL.RawQuery
		w.WriteHeader(status)
		w.Write([]byte(chileanPage))
	}))
	defer server.Close()
	store := chilean("cl-jumbo", server.URL, nil)

	found, err := store.Search("arroz & más")
	if err != nil || len(found) != 2 {
		t.Fatalf("unexpected answer %+v, %v", found, err)
	}
	if asked != "/busqueda?ft=arroz+%26+m%C3%A1s" {
		t.Errorf("asked %s", asked)
	}
	rice := found[0]
	if rice.ID != "arroz-banquete" || rice.Source != "cl-jumbo" || rice.Name != "Arroz Banquete Grado 1 1 kg" ||
		rice.Link != server.URL+"/arroz-banquete/p" || rice.Image != "https://cdn.cl/1.jpg?v=2" ||
		rice.Price != 1790 || rice.ListPrice != 2490 || rice.UnitPrice != 1790 || rice.Unit != "KG" {
		t.Errorf("unexpected product %+v", rice)
	}
	if found[1].ID != "arroz-tucapel" || found[1].Price != 2470 {
		t.Errorf("unexpected product %+v", found[1])
	}

	// A store that says no has failed: it is not a store without products.
	status = http.StatusForbidden
	if _, err := store.Search("arroz"); err == nil || err.Error() != "cl-jumbo" {
		t.Errorf("expected the store to fail, got %v", err)
	}
}

// Santa Isabel asks for a second between requests.
func TestPauseBetweenRequests(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write([]byte(chileanPage))
	}))
	defer server.Close()
	store := chilean("cl-santaisabel", server.URL, &html.Limiter{Pause: 60 * time.Millisecond, Patience: 20 * time.Millisecond})

	if _, err := store.Search("arroz"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Search("arroz"); err == nil || requests != 1 {
		t.Errorf("the second one should not have been sent: %v, %d requests", err, requests)
	}
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if _, err := store.Search("arroz"); err != nil || requests != 2 || time.Since(start) < time.Millisecond {
		t.Errorf("the third one should have waited for its turn: %v, %d requests", err, requests)
	}
}

func TestChileanPageThatChanged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.ReplaceAll(chileanPage, "$", "CLP ")))
	}))
	defer server.Close()
	if _, err := chilean("cl-jumbo", server.URL, nil).Search("arroz"); err == nil {
		t.Error("products without prices are a page that changed")
	}
}
