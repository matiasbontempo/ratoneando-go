// Package inflation computes the Ratoneando index from recorded prices. It has no dependencies
// on the database or the scrapers: it works on plain readings, so every rule can be tested.
// See docs/specs/price-history-and-index.md, Part B.
package inflation

import (
	"strings"
)

// Product is a store product as the history database knows it.
type Product struct {
	Source     string
	ID         string
	Name       string
	Unit       string
	UnitFactor float64
}

// Item is one line of the basket: a kind of product and a pack size. The words decide which
// store products can stand for it.
type Item struct {
	ID       string
	Name     string
	Food     bool     // counts for the food-only series, the one to compare with INDEC's food and beverages
	Include  []string // every one must be in the name; "a|b" accepts either
	Exclude  []string
	Unit     string  // KG, LT or UN, as the extractor reports it
	Min, Max float64 // pack size in that unit
}

// Items is the proposed basket.
var Items = []Item{
	// Almacén
	{ID: "arroz", Name: "Arroz largo fino 1 kg", Food: true, Include: []string{"arroz", "largo|00000|0000"}, Exclude: []string{"integral", "galleta", "galletitas", "saborizado", "listo"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "fideos", Name: "Fideos secos largos 500 g", Food: true, Include: []string{"fideos|spaghetti", "spaghetti|tallarin|tallarines"}, Exclude: []string{"frescos", "integral", "integrales", "gluten", "huevo"}, Unit: "KG", Min: 0.5, Max: 0.5},
	{ID: "harina", Name: "Harina de trigo 000 1 kg", Food: true, Include: []string{"harina", "000"}, Exclude: []string{"leudante", "integral", "0000"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "polenta", Name: "Polenta 500 g", Food: true, Include: []string{"polenta"}, Exclude: []string{"saborizada", "queso"}, Unit: "KG", Min: 0.45, Max: 0.5},
	{ID: "aceite", Name: "Aceite de girasol 1,5 L", Food: true, Include: []string{"aceite", "girasol"}, Exclude: []string{"oliva", "alto", "atun"}, Unit: "LT", Min: 1.5, Max: 1.5},
	{ID: "azucar", Name: "Azúcar 1 kg", Food: true, Include: []string{"azucar"}, Exclude: []string{"sin", "cero", "impalpable", "mascabo", "rubia", "galletitas", "menos", "light", "organica"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "sal", Name: "Sal fina 500 g", Food: true, Include: []string{"sal", "fina"}, Exclude: []string{"sin", "light", "marina", "bajo"}, Unit: "KG", Min: 0.5, Max: 0.5},
	{ID: "yerba", Name: "Yerba mate 1 kg", Food: true, Include: []string{"yerba"}, Exclude: []string{"compuesta", "organica", "despalada", "saborizada"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "cafe", Name: "Café molido 500 g", Food: true, Include: []string{"cafe", "molido"}, Exclude: []string{"capsulas", "descafeinado"}, Unit: "KG", Min: 0.45, Max: 0.5},
	{ID: "pure_tomate", Name: "Puré de tomate 520 g", Food: true, Include: []string{"pure", "tomate"}, Unit: "KG", Min: 0.5, Max: 0.53},
	{ID: "arvejas", Name: "Arvejas en lata 300 a 350 g", Food: true, Include: []string{"arvejas"}, Exclude: []string{"congeladas", "partidas", "jardinera"}, Unit: "KG", Min: 0.3, Max: 0.35},
	{ID: "lentejas", Name: "Lentejas secas 400 a 500 g", Food: true, Include: []string{"lentejas"}, Exclude: []string{"lata", "remojadas", "guiso"}, Unit: "KG", Min: 0.4, Max: 0.5},
	{ID: "atun", Name: "Atún en lata 170 g", Food: true, Include: []string{"atun"}, Exclude: []string{"gato", "perro", "ensalada", "pate"}, Unit: "KG", Min: 0.16, Max: 0.18},
	{ID: "mayonesa", Name: "Mayonesa 475 g", Food: true, Include: []string{"mayonesa"}, Exclude: []string{"light", "vegana", "oliva", "sachet"}, Unit: "KG", Min: 0.45, Max: 0.5},
	{ID: "mermelada", Name: "Mermelada 454 g", Food: true, Include: []string{"mermelada"}, Exclude: []string{"light", "diet", "reducida", "sin"}, Unit: "KG", Min: 0.39, Max: 0.46},
	{ID: "dulce_de_leche", Name: "Dulce de leche 400 g", Food: true, Include: []string{"dulce", "leche"}, Exclude: []string{"alfajor", "alfajores", "helado", "light", "postre", "galletitas", "relleno", "rellenas"}, Unit: "KG", Min: 0.4, Max: 0.4},
	{ID: "galletitas_agua", Name: "Galletitas de agua 100 a 350 g", Food: true, Include: []string{"galletitas|galletas|crackers", "agua|crackers"}, Exclude: []string{"integral", "integrales", "salvado", "arroz"}, Unit: "KG", Min: 0.1, Max: 0.35},
	{ID: "galletitas_surtidas", Name: "Galletitas surtidas 400 g", Food: true, Include: []string{"galletitas|galletas", "surtidas|surtido|variedad"}, Unit: "KG", Min: 0.39, Max: 0.42},
	{ID: "pan_lactal", Name: "Pan de molde blanco 500 a 600 g", Food: true, Include: []string{"pan", "blanco|lactal|mesa"}, Exclude: []string{"rallado", "integral", "salvado", "hamburguesa", "pancho", "semillas", "gluten"}, Unit: "KG", Min: 0.45, Max: 0.62},
	{ID: "pan_rallado", Name: "Pan rallado 500 g", Food: true, Include: []string{"pan|rebozador", "rallado"}, Exclude: []string{"saborizado", "gluten", "integral"}, Unit: "KG", Min: 0.5, Max: 0.5},

	// Lácteos y frescos envasados
	{ID: "leche", Name: "Leche entera 1 L", Food: true, Include: []string{"leche", "entera"}, Exclude: []string{"polvo", "chocolatada", "deslactosada", "cabra"}, Unit: "LT", Min: 1, Max: 1},
	{ID: "leche_en_polvo", Name: "Leche en polvo entera 800 g", Food: true, Include: []string{"leche", "polvo", "entera"}, Exclude: []string{"infantil", "bebe"}, Unit: "KG", Min: 0.8, Max: 0.8},
	{ID: "manteca", Name: "Manteca 200 g", Food: true, Include: []string{"manteca"}, Exclude: []string{"cacao", "mani", "light", "sabor", "galletitas"}, Unit: "KG", Min: 0.2, Max: 0.2},
	{ID: "yogur", Name: "Yogur 900 g a 1 kg", Food: true, Include: []string{"yogur|yogurt"}, Exclude: []string{"griego", "descremado", "light", "deslactosado"}, Unit: "KG", Min: 0.9, Max: 1},
	{ID: "queso_crema", Name: "Queso crema 290 g", Food: true, Include: []string{"queso", "crema|untable"}, Exclude: []string{"light", "descremado", "ciboulette", "jamon", "salame"}, Unit: "KG", Min: 0.28, Max: 0.3},
	{ID: "huevos", Name: "Huevos, 12 unidades", Food: true, Include: []string{"huevos"}, Exclude: []string{"codorniz", "pascua", "chocolate", "fideos", "campo"}, Unit: "UN", Min: 12, Max: 12},
	{ID: "salchichas", Name: "Salchichas 190 a 225 g", Food: true, Include: []string{"salchichas"}, Exclude: []string{"viena", "vegetal", "perro"}, Unit: "KG", Min: 0.19, Max: 0.23},

	// Carnes, frutas y verduras, por kilo
	{ID: "carne_picada", Name: "Carne picada, por kg", Food: true, Include: []string{"picada", "carne|comun|especial"}, Exclude: []string{"cerdo", "pollo", "fiambre"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "pollo", Name: "Pollo entero, por kg", Food: true, Include: []string{"pollo"}, Exclude: []string{"suprema", "pata", "muslo", "medallon", "medallones", "caldo", "patitas", "milanesa", "alas", "alimento", "sopa"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "papa", Name: "Papa, por kg", Food: true, Include: []string{"papa"}, Exclude: []string{"fritas", "pure", "congelada", "congeladas", "bastones", "noisette", "snack"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "cebolla", Name: "Cebolla, por kg", Food: true, Include: []string{"cebolla"}, Exclude: []string{"morada", "verdeo", "polvo", "congelada", "sopa", "aros"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "tomate", Name: "Tomate, por kg", Food: true, Include: []string{"tomate"}, Exclude: []string{"pure", "salsa", "cherry", "triturado", "perita", "extracto", "lata", "seco"}, Unit: "KG", Min: 1, Max: 1},
	{ID: "banana", Name: "Banana, por kg", Food: true, Include: []string{"banana"}, Exclude: []string{"organica", "chips", "yogur", "postre"}, Unit: "KG", Min: 1, Max: 1},

	// Bebidas
	{ID: "gaseosa", Name: "Gaseosa cola 2,25 L", Food: true, Include: []string{"cola"}, Exclude: []string{"combo", "pack", "zero", "light", "azucar"}, Unit: "LT", Min: 2.25, Max: 2.25},
	{ID: "agua", Name: "Agua sin gas 1,5 a 2 L", Food: true, Include: []string{"agua", "sin", "gas"}, Exclude: []string{"saborizada", "pack", "combo"}, Unit: "LT", Min: 1.5, Max: 2},
	{ID: "cerveza", Name: "Cerveza en lata 473 ml", Food: true, Include: []string{"cerveza"}, Exclude: []string{"pack", "combo", "alcohol", "ipa"}, Unit: "LT", Min: 0.473, Max: 0.473},

	// Limpieza e higiene
	{ID: "lavandina", Name: "Lavandina 1 L", Include: []string{"lavandina"}, Exclude: []string{"gel", "ropa"}, Unit: "LT", Min: 1, Max: 1},
	{ID: "detergente", Name: "Detergente 500 a 750 ml", Include: []string{"detergente"}, Exclude: []string{"ropa", "lavavajillas", "polvo"}, Unit: "LT", Min: 0.5, Max: 0.75},
	{ID: "jabon_tocador", Name: "Jabón de tocador 125 g", Include: []string{"jabon"}, Exclude: []string{"liquido", "ropa", "polvo", "pan", "pack"}, Unit: "KG", Min: 0.12, Max: 0.125},
	{ID: "pasta_dental", Name: "Pasta dental 70 a 100 g", Include: []string{"dental|dentifrica", "pasta|crema"}, Exclude: []string{"nino", "ninos", "pack", "hilo", "cepillo"}, Unit: "KG", Min: 0.07, Max: 0.1},
}

var plain = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "-", " ", ".", " ", ",", " ", "/", " ", "(", " ", ")", " ",
)

func words(text string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(plain.Replace(strings.ToLower(text))) {
		set[word] = true
	}
	return set
}

// Matches tells whether a store product can stand for the item.
func (item Item) Matches(p Product) bool {
	const tolerance = 0.0005
	if p.Unit != item.Unit || p.UnitFactor < item.Min-tolerance || p.UnitFactor > item.Max+tolerance {
		return false
	}

	name := words(p.Name)
	for _, wanted := range item.Include {
		found := false
		for _, option := range strings.Split(wanted, "|") {
			found = found || name[option]
		}
		if !found {
			return false
		}
	}
	for _, unwanted := range item.Exclude {
		if name[unwanted] {
			return false
		}
	}
	return true
}

func itemByID(id string) (Item, bool) {
	for _, item := range Items {
		if item.ID == id {
			return item, true
		}
	}
	return Item{}, false
}
