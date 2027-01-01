package scrapers

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ratoneando/cores/vtex"
	"ratoneando/products"
	"ratoneando/unit"
)

// Names and prices as the stores wrote them on 2026-12-31, with the price per unit worked out by hand.
func TestColombianUnitPrices(t *testing.T) {
	for _, tc := range []struct {
		name  string
		price float64
		unit  string
		per   float64
	}{
		// Éxito and Carulla, with the two spaces they leave before the unit
		{"Arroz ROA blanco fortiplus (3000  gr)", 12900, "KG", 4300},
		{"Leche FRESCAMPO entera UHT maxilitro paquete (6600  ml)", 23100, "LT", 3500},
		{"Leche ALQUERIA semidescremada deslactosada sixpack (6000  ml)", 35050, "LT", 5841.67},
		{"Leche deslactosada ALPINA caja x4und 1l (4000  ml)", 20700, "LT", 5175},
		{"Huevos AA KIKES Rojo Pet (30  und)", 24900, "UN", 830},
		{"Huevos GALLINA FELIZ X 42 (42  und)", 33530, "UN", 798.33},
		{"Papel higiénico SCOTT Cuidado Completo (360  mts)", 16480, "MT", 45.78},
		{"Papel higiénico SCOTT 2 en1 jumbo 3 hojas (12  UNIDAD)", 20950, "UN", 1745.83},

		// Olímpica
		{"Arroz Diana 5 Kg", 19850, "KG", 3970},
		{"ARROZ TAILANDES 2.500 G", 12990, "KG", 5196},
		{"Arroz Diana Paca 12,5 Kg X25 Unds", 49990, "KG", 3999.2},
		{"Leche Alpina Uht Deslactosada 1,1 Lt X6 Unds", 29990, "LT", 4543.94},
		{"Leche Colanta Uht Entera 1000 Ml X6 Unds", 28320, "LT", 4720},
		{"LECHE UHT OLIMPICA ENT BSA 800ML X6", 17990, "LT", 3747.92},
		{"HUEVO AAA RJO PET X15 un KIKES", 15990, "UN", 1066},
		{"HUEVO X 30 UNDS TIPO A", 16490, "UN", 549.67},
		{"Papel Higiénico Familia Acolchamax Mega Rollo 29,6 Mts X12 Unds", 28900, "MT", 80.28},
		{"PAPEL HIGIENICO SUPPRA CARE TRIP HOJ 33 M X12 ROLL", 14800, "MT", 37.37},
		{"PAPEL HIGIENICO SUPPRA CARE BCO ECN 3H 20M X16", 14400, "MT", 45},
		{"PAPEL HIGIÉNICO ROSAL 3P PLUS MEGA PACK 20M X15R", 16965, "MT", 56.55},
		{"PAPEL HIGIENICO SCOTT DOBLE HOJA X 16 ROLLOS X 20M", 13900, "MT", 43.44},
		{"CAFE SELLO ROJO 425G", 22490, "KG", 52917.65},
		{"Detergente en Polvo Ariel Triple Poder 5kg Jabón para Ropa", 42990, "KG", 8598},

		// Jumbo
		{"Arroz Diana blanco x5kg", 19490, "KG", 3898},
		{"Arroz Castellano Premium blanco x2.5kg", 21440, "KG", 8576},
		{"Arroz Diana blanco x25und x500g c-u", 62690, "KG", 5015.2},
		{"Leche Deslactosada Alqueria 1L x6unds", 34390, "LT", 5731.67},
		{"Leche Entera Colanta Bolsa x6 Und x1000ml", 26990, "LT", 4498.33},
		{"Huevos AA rojos Cuisine&Co x30und", 18690, "UN", 623},
		{"Papel Higiénico Scott Cuidado Completo Triple Hoja - 12 rollos", 17890, "UN", 1490.83},
		{"Papel higiénico Suave Gold triple hoja x12und x32m c-u", 35900, "MT", 93.49},
		{"Papel Higiénico Scott  Premium Triple Hoja 40 metros - 8 rollos", 20467, "MT", 63.96},
		{"Cafe Colcafe Clásico Instantáneo 48 Sobres 1.5g c/u", 12150, "KG", 168750},
		{"Detergente Líquido Ariel Limpieza Profunda 3.7L", 90690, "LT", 24510.81},

		// Megatiendas, on 2027-01-01
		{"Arroz Diana x 2500 g", 11590, "KG", 4636},
		{"Arroz Leopardo Gourmet x 2.5 kg", 12490, "KG", 4996},
		{"Paca Arroz Pa Todo 25 unds x 500 g c/u", 44090, "KG", 3527.2},
		{"Arroz Don quijote Paca 25 unds x 450 g c/u", 38690, "KG", 3439.11},
		{"Leche Entera Campo Blanco 6 unds x 900 ml c/u", 20990, "LT", 3887.04},
		{"Leche Deslactosada Alpina 6 unds x 1.1 L c/u", 41990, "LT", 6362.12},
		{"Huevos Avinal Tipo AA Blanco Amarillo x 30 und", 15690, "UN", 523},
		{"Huevos Kikes Tipo AAA Rojo Pet x 15 unds", 14290, "UN", 952.67},
		{"Papel Higiénico Suave Gold Triple Hoja 12 und x 32 m c/u", 28290, "MT", 73.67},
		{"Papel Higiénico Suave Soft Care 12 unds x 28 metros c/u", 28590, "MT", 85.09},
		{"Papel Higienico Rosal Ultrarendidor 4 unds x 42 Mt c/u", 10990, "MT", 65.42},
		{"Papel Higiénico Scott Cuidado Completo x 12 unds", 13990, "UN", 1165.83},
		{"Café Instantáneo Colcafé Clásico x 85 g", 16990, "KG", 199882.35},
		{"Aceite de Oleina Ricaceite x 3000 cm3", 19990, "LT", 6663.33},
		{"Aceite Diana Vitamina A y D x 900 cm3", 9950, "LT", 11055.56},
		{"Gaseosa Coca Cola x 1.5 L", 4900, "LT", 3266.67},
		{"Gaseosa Coca Cola x 3 L + Quatro x 3 L", 13230, "LT", 2205},
		{"Gaseosa Postobón 2 unds x 3.125 ml c/u gratis Pet", 11475, "LT", 1836},
		{"Gaseosa Postobón Manzana/Colombiana 2 unds x 1.5 L c/u", 9000, "LT", 3000},
		{"Alimento Donkat Snack Atun 4 unds x 48 g c/u", 6392, "KG", 33291.67},

		// Mercacentro, on 2027-01-01. Only rice was seen.
		{"Arroz Mercacentro 5000 g", 19500, "KG", 3900},
		{"Arroz Roa 12500 g", 49900, "KG", 3992},
		{"Arroz Diana 1000 g", 4300, "KG", 4300},
		{"Arroz Diana Arroba x 25 und 500 g c/u", 53500, "KG", 4280},
		{"Arroz Mercacentro Arroba 12500 g", 48900, "KG", 3912},
	} {
		product := products.ExtendedSchema{Name: tc.name, Price: tc.price}
		adaptColombian(&product)
		got := unit.CalculateUnitInfo(product)
		if got.Unit != tc.unit || math.Abs(got.UnitPrice-tc.per) > 0.01 {
			t.Errorf("%s: expected %.2f per %s, got %.2f per %s (read as %q)",
				tc.name, tc.per, tc.unit, got.UnitPrice, got.Unit, product.SizeText)
		}
		if got.Name != tc.name {
			t.Errorf("the name people see changed: %q", got.Name)
		}
	}
}

func TestColombianCategory(t *testing.T) {
	for path, expected := range map[string]string{
		"/Mercado/Despensa/Granos y arroz/":         "/Despensa/Granos y arroz/",
		"/Supermercado/Aseo del Hogar/Detergentes/": "/Aseo del Hogar/Detergentes/",
		"/Despensa/Granos/Arroz/":                   "/Despensa/Granos/Arroz/",
		"/Electrodomésticos/":                       "/Electrodomésticos/",
		"/Mercado/":                                 "/Mercado/",
		"":                                          "",
	} {
		if got := colombianCategory(path); got != expected {
			t.Errorf("%s: expected %s, got %s", path, expected, got)
		}
	}
}

// The whole way, with an answer as the ones of Éxito and Carulla.
func TestColombianStore(t *testing.T) {
	var locale string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		locale = r.URL.Query().Get("locale")
		w.Write([]byte(`{"data":{"productSearch":{"products":[
{"productId":"1","productName":"Arroz DIANA blanco vitamor (5000  gr)","linkText":"arroz-diana","categories":["/Mercado/Despensa/Granos y arroz/","/Mercado/Despensa/","/Mercado/"],"items":[{"ean":"7702511000045","measurementUnit":"un","images":[{"imageUrl":"https://x/1.jpg"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":22860,"ListPrice":22860,"AvailableQuantity":10}}]}]},
{"productId":"2","productName":"Cafetera Prensa Francesa 800ml","linkText":"cafetera","categories":["/Electrodomésticos/"],"items":[{"ean":"","measurementUnit":"un","images":[{"imageUrl":"https://x/2.jpg"}],"sellers":[{"sellerDefault":false,"commertialOffer":{"Price":0,"AvailableQuantity":0}},{"sellerDefault":true,"commertialOffer":{"Price":110990,"AvailableQuantity":5}}]}]}
]}}}`))
	}))
	defer server.Close()

	found, err := colombian("co-carulla", server.URL, "").Search("arroz")
	if err != nil || len(found) != 2 {
		t.Fatalf("unexpected answer %v, %v", found, err)
	}
	if locale != "es-CO" {
		t.Errorf("the store was asked in %q", locale)
	}
	rice := found[0]
	if rice.Source != "co-carulla" || rice.Price != 22860 || rice.Unit != "KG" || rice.UnitPrice != 4572 || rice.Category != "/Despensa/Granos y arroz/" {
		t.Errorf("unexpected product %+v", rice)
	}
	if found[1].Price != 110990 {
		t.Errorf("expected the price of the seller that has it, got %v", found[1].Price)
	}
}

func TestCountries(t *testing.T) {
	byDefault, ok := CountryFor("")
	named, _ := CountryFor("ar")
	if !ok || byDefault.Code != "ar" || named.Code != "ar" || !byDefault.PostalCodes {
		t.Fatalf("without a country it must be Argentina, got %+v", byDefault)
	}
	if _, ok := CountryFor("xx"); ok {
		t.Error("xx is not a country")
	}

	// What Argentina had before there were countries: the history and the cache already use these names.
	var sources []string
	for _, store := range byDefault.Stores {
		sources = append(sources, store.Source)
	}
	if got := strings.Join(sources, " "); got != "carrefour diaonline disco jumbo masonline vea" {
		t.Errorf("the stores of Argentina changed: %s", got)
	}
	if key := byDefault.CacheKey("arroz"); key != "V2:arroz" {
		t.Errorf("the cache of Argentina changed: %s", key)
	}

	seen := map[string]bool{}
	for code, country := range countries {
		if country.Code != code {
			t.Errorf("%s says it is %s", code, country.Code)
		}
		if code != defaultCountry && country.CacheKey("arroz") == "arroz" {
			t.Errorf("%s shares the cache of Argentina", code)
		}
		for _, store := range country.Stores {
			if seen[store.Source] {
				t.Errorf("two stores report %s", store.Source)
			}
			seen[store.Source] = true
			if code != defaultCountry && !strings.HasPrefix(store.Source, code+"-") {
				t.Errorf("%s must start with the country", store.Source)
			}
		}
	}
}

// The search of Argentina has to be the same one, letter by letter.
func TestArgentineSearchIsInItsLanguage(t *testing.T) {
	if url := vtex.SearchUrl("arroz"); !strings.Contains(url, "locale=es-AR") {
		t.Errorf("unexpected url %s", url)
	}
}
