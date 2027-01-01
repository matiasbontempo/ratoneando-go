package scrapers

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"ratoneando/cores/html"
	"ratoneando/products"
	"ratoneando/unit"
)

// Cards as the three stores wrote them on 2027-01-01, with the price per unit worked out by hand.
func TestUruguayanCards(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		price      float64
		unit       string
		per        float64
	}{
		{"Arroz SAMAN Blanco 1 kg", "SAMAN $ 75 Agregar", 75, "KG", 75},
		{"Arroz BLUE PATNA 1 kg", "▣ ▣ BLUE PATNA $ 72 $ 59 Genera sticker extra", 59, "KG", 59},
		{"Leche fresca CONAPROLE descremada 1 L", "$ 45,2", 45.2, "LT", 45.2},
		// 194 is only with the card of a bank
		{"Papel higiénico HIGIENOL premiun doble Hoja 30 m x 8 un.", "▣ HIGIENOL $ 289 $ 215 $ 194 ▣ ▣ 10%OFF Genera sticker extra", 215, "MT", 0.9},
		{"Papel higiénico HIGIENOL sin fin plus x 4 un. 60m", "$ 147", 147, "MT", 0.61},
		{"Papel higiénico HIGIENOL Sin Fin 60 m x 8", "$ 282", 282, "MT", 0.59},
		{"Papel higiénico NOBLE 30 m x 16 un", "$ 186", 186, "MT", 0.39},
		{"Papel higiénico ELITE suave y resistente 12 un.", "$ 287", 287, "UN", 23.92},
		{"Queso muzzarella CONAPROLE 50 g", "CONAPROLE $ 31 $ 620 / kg", 31, "KG", 620},
		{"Queso Ricota CONAPROLE 500 g", "$ 195", 195, "KG", 390},
		{"Banana ecuador aprox. x 200 g", "$ 119 / kg $ 24", 24, "KG", 119},
		{"Asado 5 Costillas en Tira Congelado VILA 1 kg aprox.", "$ 1019 / kg $ 1019", 1019, "KG", 1019},
		{"Asado Angus LAS PIEDRAS al Vacío Feedlot x 1,2 kg aprox.", "$ 1059 / kg $ 1271", 1271, "KG", 1059},
		// Without another discount, the one of the card comes right after the price of everyone.
		{"Muffins Banana y Avena MINIFOODIE 272 g", "$ 513 $ 410 ▣ ▣ 20%OFF", 513, "KG", 1886.03},
		{"Televisor", "$ 12.990", 12990, "", 12990},
	} {
		found, ok := readUruguayan(html.Card{Name: tc.name, Text: tc.text})
		found.Name = tc.name
		got := unit.CalculateUnitInfo(found)
		if !ok || got.Price != tc.price || got.Unit != tc.unit || math.Abs(got.UnitPrice-tc.per) > 0.01 {
			t.Errorf("%s: expected %.2f, %.2f per %s, got %.2f, %.2f per %s", tc.name, tc.price, tc.per, tc.unit,
				got.Price, got.UnitPrice, got.Unit)
		}
	}
	if _, ok := readUruguayan(html.Card{Name: "Arroz", Text: "Sin stock"}); ok {
		t.Error("there is no price")
	}
}

// Names of El Dorado
func TestElDoradoSizes(t *testing.T) {
	for _, tc := range []struct {
		name string
		unit string
		per  float64
	}{
		{"Arroz Blue Patna 1Kg", "KG", 100},
		{"Arroz Vida 1K", "KG", 100},
		{"Arroz Blue Patna 5Kg", "KG", 20},
		{"Arroz Monte Cudine Queso 200Gr", "KG", 500},
		{"Papel Higienico Noble 16Un X30Mt", "MT", 0.21},
		{"Papel Higienico Noble Clasico 33mx4un", "MT", 0.76},
		{"Papel Higienico Higienol Texturado Blanco 4Unx30M", "MT", 0.83},
		{"Papel Higienico Regio Premium 12unx30mtrs", "MT", 0.28},
		{"Papel Higienico Higienol Sin Fin 60Mt 4Rollos", "MT", 0.42},
		{"Papel Higienico Elite Suave Y Resistente Doble Hoja 4 Unidades 30 Mts C/U", "MT", 0.83},
	} {
		got := unit.CalculateUnitInfo(products.ExtendedSchema{Name: tc.name, Price: 100, SizeText: uruguayanSize(tc.name)})
		if got.Unit != tc.unit || math.Abs(got.UnitPrice-tc.per) > 0.01 {
			t.Errorf("%s: %v per %s", tc.name, got.UnitPrice, got.Unit)
		}
	}
}

func TestUruguayanStore(t *testing.T) {
	asked := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.EscapedPath()
		w.Write([]byte(`<html><body><div><header>$0,00</header><main><span>$29,00 - $1.990,00</span><ul>
<li><div><img alt="Promo" src="https://cdn.uy/promo.png"><a href="/product/arroz-saman-1-kg/240001"><img alt="Arroz SAMAN 1 kg" src="data:image/gif;base64,R0" data-src="https://cdn.uy/1.jpg"></a></div>
<div><h3><a href="/product/arroz-saman-1-kg/240001">Arroz SAMAN 1 kg</a></h3><a href="/marca/saman">SAMAN</a>
<div><div><div><span>$</span><span>89</span></div><div><span>$</span><span>75</span></div></div></div></div></li>
</ul></main></div></body></html>`))
	}))
	defer server.Close()

	found, err := uruguayan("uy-disco", server.URL).Search("papel higiénico")
	if err != nil || len(found) != 1 {
		t.Fatalf("unexpected answer %+v, %v", found, err)
	}
	if asked != "/productos/keyword/papel%20higi%C3%A9nico" {
		t.Errorf("asked %s", asked)
	}
	rice := found[0]
	if rice.ID != "240001" || rice.Source != "uy-disco" || rice.Name != "Arroz SAMAN 1 kg" || rice.Price != 75 ||
		rice.ListPrice != 89 || rice.Unit != "KG" || rice.Image != "https://cdn.uy/1.jpg" ||
		rice.Link != server.URL+"/product/arroz-saman-1-kg/240001" {
		t.Errorf("unexpected product %+v", rice)
	}
}
