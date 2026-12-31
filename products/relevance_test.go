package products_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"ratoneando/products"
	"ratoneando/unit"
)

// realSearches reads what the stores answered, as the search controller gets it.
func realSearches(t *testing.T) map[string][]products.Schema {
	t.Helper()
	raw, err := os.ReadFile("testdata/searches.txt")
	if err != nil {
		t.Fatal(err)
	}

	searches := map[string][]products.Schema{}
	var query, source string
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			source = strings.TrimPrefix(line, "## ")
		case strings.HasPrefix(line, "# "):
			query = strings.TrimPrefix(line, "# ")
		case line != "":
			// The name can have a "|" of its own.
			fields := strings.Split(line, " | ")
			last := len(fields) - 1
			price, err := strconv.ParseFloat(fields[last], 64)
			if err != nil {
				t.Fatalf("bad line %q", line)
			}
			searches[query] = append(searches[query], unit.CalculateUnitInfo(products.ExtendedSchema{
				Source:   source,
				Name:     strings.Join(fields[:last-1], " | "),
				Category: fields[last-1],
				Price:    price,
			}))
		}
	}
	return searches
}

func search(list []products.Schema, query string) (found, related []string) {
	for _, product := range products.Sort(products.MarkRelated(products.Filter(list, query), query)) {
		if product.Related {
			related = append(related, product.Name)
		} else {
			if len(related) > 0 {
				found = append(found, "OUT OF ORDER: "+product.Name)
			}
			found = append(found, product.Name)
		}
	}
	return found, related
}

func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

func TestRealSearches(t *testing.T) {
	searches := realSearches(t)
	tests := []struct {
		query   string
		first   string   // the cheapest of what people are looking for
		found   int      // how many are
		related []string // these mention the query, so they go last
		dropped []string // these are not in the results
	}{
		{
			query: "asado", first: "Asado De Tira Congelado 1,2 Kg", found: 15,
			related: []string{
				"Carbon vegetal asados x 4 kg", "Cuchillo Mango Tavola Para Asado X 3 Un Tramontina",
				"Tenedor Asado Acacia -  La Hacienda - 41 X 3,5 Cm", "Espatula Asado Acacia 42 X 9cm La Hacienda",
				"Kit de Asado Premium – Cuchillo + Chaira + Funda de Cuero | SCHMIEDEN",
				"Sal 5 Pimientas Locos X El Asado 150g", "Mayonesa Sabor Asado Hellmanns 250 Ml.",
				"Papas Fritas Lays Asado 77 Gr.",
			},
			dropped: []string{"Sal gruesa Dos Estrellas 1 kg.", "Colita de cuadril de Novillito x kg"},
		},
		{
			query: "chocolate amargo", first: "Tableta de chocolate semi amargo Nestlé 90 grs", found: 7,
			related: []string{
				"Helado Holsom Proteico De Chocolate Amargo X 1", "Galletitas Chocotablet Chocolate Amargo 150gr Gullon",
				"Snacks Garbanzos Bañados Sabor Chocolate Semi-amargo 40 Grs Fit Beans",
				"Frambuesa Bañada Chocolate Amargo Aguila 150 Gr.",
			},
			dropped: []string{"Cereal Azucarado DIA Chocolate Semiamargo 200 Gr.", "Oblea Kitkat Dark 4 Fingers 41,5 grs"},
		},
		{query: "yerba 1kg playadito", first: "Yerba Mate Suave Playadito 1kg", found: 2},
		{query: "aceite natura girasol", first: "Aceite De Girasol Natura 1.5 L", found: 6},
		{query: "leche", first: "Leche UAT parcialmente descremada Carrefour classic brik 1 lt.", found: 7},
		{
			query: "sal", first: "Sal Gruesa Aliada 1 Kg", found: 6,
			dropped: []string{"Limpiador Oido con Camara HD + 7 Accesorios"},
		},
		{
			query: "pan", first: "", found: 8,
			related: []string{"Levadura seca instantánea Calsa Mi Pan 10 g."},
		},
		{query: "queso", first: "Queso cuartirolo Tremblay x kg.", found: 6},
		{query: "huevo", first: "Huevo blanco El Mercado carton 30 uni", found: 7},
		{
			query: "jabón", first: "", found: 6,
			related: []string{"jabónera Carrefour beige", "Jabonera Kaprimu relieve vidrio"},
		},
		{query: "coca cola", first: "", found: 4},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			found, related := search(searches[tt.query], tt.query)
			t.Logf("found:\n  %s\nrelated:\n  %s", strings.Join(found, "\n  "), strings.Join(related, "\n  "))
			if len(found) != tt.found {
				t.Errorf("expected %d products, got %d", tt.found, len(found))
			}
			if tt.first != "" && len(found) > 0 && found[0] != tt.first {
				t.Errorf("expected %q first, got %q", tt.first, found[0])
			}
			for _, name := range tt.related {
				if !contains(related, name) {
					t.Errorf("expected %q to go last", name)
				}
			}
			for _, name := range tt.dropped {
				if contains(found, name) || contains(related, name) {
					t.Errorf("did not expect %q", name)
				}
			}
		})
	}
}

func TestFilterWords(t *testing.T) {
	tests := []struct {
		query string
		name  string
		want  bool
	}{
		{"yerba playadito 1kg", "Yerba Mate Playadito Suave 1 Kg.", true},
		{"1 kilo yerba", "Yerba Mate Playadito Suave 1000 Gr", true},
		{"yerba 500", "Yerba Mate Playadito 500 Gr", true},
		{"yerba 500g", "Yerba Mate Playadito 1 Kg", false},
		{"coca 2.25", "Gaseosa Coca-Cola Sabor Original 2,25 Lt.", true},
		{"coca 2,25l", "Gaseosa Coca Cola 2.25 L", true},
		{"leche 1 litro", "Leche Entera 1 L", true},
		{"leche 3%", "Leche La serenisima clásica 3% 1L", true},
		{"huevos", "Huevo Blanco Grande 12 Ud.", true},
		{"jabones", "Jabón de Tocador Dove", true},
		{"galletas", "Galletitas Oreo 118 g", true},
		{"mananita", "Yerba Mañanita 1 Kg", true},
		{"hellmanns", "Mayonesa Hellmann's 250 Ml", true},
		{"7up", "Gaseosa 7 Up 2,25 L", true},
		{"cocacola", "Gaseosa Coca Cola 1.5 L", true},
		{"cocacola", "Coca-cola Zero 354 Ml", true},
		{"coca cola", "Gaseosa Cocacola 1.5 L", true},
		{"cocacola zero 1,5l", "Gaseosa cola Coca Cola Zero 1,5 lts", true},
		{"cocacola", "Gaseosa Cola Pepsi 1.5 L", false},
		{"sevenup", "Gaseosa lima limón 7 Up sin azúcar 1,5 lts", true},
		{"seven up", "Gaseosa regular Lima Limón 7 Up 2 lts", true},
		{"7up", "Gaseosa Seven Up 2 L", true},
		{"seven up", "Aromatizante Textil Oriente 250ml Seven Scents", false},
		{"casan crem", "Queso Crema Casancrem 290 g", true},
		{"casancrem", "Queso Casan Crem 290 g", true},
		{"casan crem", "Queso Cremoso La Seren Cremon", false},
		{"mananitas", "Yerba Mate 4flex Mañanita 1 Kg", true},
		{"laserenisima", "Manteca La Serenisima 100 Gr", true},
		{"laserenisima", "Leche Las Tres Niñas 1 L", false},
		{"yerba 1k", "Yerba Mate Playadito Suave 1 Kg.", true},
		{"dosanclas", "Sal Fina Dos Anclas 500 Gr", true},
		{"lecheentera", "Leche Entera 1 L", true},
		{"dulce de leche", "Dulce Leche La Serenisima 400 g", true},
		{"choco", "Chocolate Aguila 150 g", true},
		{"galletitas sin sal", "Galletitas Crackers con Sal", false},
		{"te", "Aceite De Girasol Natura", false},
		{"ron", "Arroz Gallo Oro 1 Kg", false},
		{"pan", "Papel Higienico Elite", false},
		{"sal", "Salsa Golf Hellmanns", false},
		{"", "Leche", false},
		{"!!", "Leche", false},
	}
	for _, tt := range tests {
		got := len(products.Filter([]products.Schema{{Name: tt.name}, {}}, tt.query)) == 1
		if got != tt.want {
			t.Errorf("%q in %q: expected %v, got %v", tt.query, tt.name, tt.want, got)
		}
	}
}

func TestFilterForgivesTyposOnlyWhenNothingMatches(t *testing.T) {
	list := []products.Schema{{Name: "Leche La Serenísima 1 L"}, {Name: "Mayonesa Natura 500 g"}}
	for query, want := range map[string]int{"serenisma": 1, "mayoneza": 1, "natura": 1, "xyzxyz": 0} {
		if got := products.Filter(list, query); len(got) != want {
			t.Errorf("%q: expected %d, got %d", query, want, len(got))
		}
	}
	// "asado" is one letter away from "asador", but there are products that really have the word.
	list = []products.Schema{{Name: "Asado de Tira"}, {Name: "Vasado Estampado"}}
	if got := products.Filter(list, "asado"); len(got) != 1 {
		t.Errorf("expected only the exact word, got %v", got)
	}
}

func TestFilterByBarcode(t *testing.T) {
	list := []products.Schema{
		{ID: "1", Name: "Yerba Mate Playadito 1 Kg", Barcodes: []string{"7793704000928"}},
		{ID: "2", Name: "Yerba Mate Taragui 1 Kg", Barcodes: []string{"7790387000000", ""}},
		{ID: "3", Name: "Yerba 7793704000928"},
	}
	if got := products.Filter(list, "7793704000928"); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("expected the product with that barcode, got %v", got)
	}
	if got := products.Filter(list, "07793704000928"); len(got) != 1 {
		t.Errorf("a leading zero is the same barcode, got %v", got)
	}
}

func TestProductsWithoutCategoryStillWork(t *testing.T) {
	list := []products.Schema{{Name: "Leche Entera 1 L"}, {Name: "Galletitas de Leche"}}
	found, related := search(list, "leche")
	if len(found) != 1 || len(related) != 1 {
		t.Errorf("expected the milk first and the cookies last, got %v and %v", found, related)
	}
}
