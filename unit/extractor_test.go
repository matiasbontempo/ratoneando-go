package unit

import (
	"ratoneando/products"
	"testing"
)

func TestExtractUnit(t *testing.T) {
	tests := []struct {
		name           string
		prod           products.ExtendedSchema
		expectedUnit   string
		expectedFactor float64
	}{
		{
			name:           "Extracts unit from title",
			prod:           products.ExtendedSchema{Name: "Gaseosa Coca Cola 2,25 Lt", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 2.25,
		},
		{
			name:           "Keeps original values if units are missing from title",
			prod:           products.ExtendedSchema{Name: "Coca-Cola", Unit: "un"},
			expectedUnit:   "un",
			expectedFactor: 1,
		},
		{
			name:           "Normalizes unitFactor if unit is not the base one",
			prod:           products.ExtendedSchema{Name: "Coca-Cola 430 ml", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 0.43,
		},
		{
			name:           "Ignores other numbers in the title",
			prod:           products.ExtendedSchema{Name: "Coca-Cola 430 ml 2", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 0.43,
		},
		{
			name:           "Ignores number before the unit",
			prod:           products.ExtendedSchema{Name: "Gaseosa Coca Cola Creations Y3000 473 Ml", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 0.473,
		},
		{
			name:           "Allows no space between number and unit",
			prod:           products.ExtendedSchema{Name: "Gaseosa Coca Cola Creations Y3000 473Ml", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 0.473,
		},
		{
			name:           "Allows comma as decimal separator",
			prod:           products.ExtendedSchema{Name: "Coca-Cola 1,430kg x KG", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 1.43,
		},
		{
			name:           "Extracts UN as unit",
			prod:           products.ExtendedSchema{Name: "Coca-Cola 8 UN", Unit: "un"},
			expectedUnit:   "UN",
			expectedFactor: 8,
		},
		{
			name:           "Extracts UNI as unit",
			prod:           products.ExtendedSchema{Name: "Pañales Babysec talle XXG ultrasoft 8 uni", Unit: "un"},
			expectedUnit:   "UN",
			expectedFactor: 8,
		},
		{
			name:           "Extracts U as unit",
			prod:           products.ExtendedSchema{Name: "Pañales Pampers Babydry Xxg 54u", Unit: "un"},
			expectedUnit:   "UN",
			expectedFactor: 54,
		},
		{
			name:           "Extracts from X KG",
			prod:           products.ExtendedSchema{Name: "Asado X KG", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unit, factor := ExtractUnit(tt.prod)
			if unit != tt.expectedUnit {
				t.Errorf("expected unit %s, got %s", tt.expectedUnit, unit)
			}
			if factor != tt.expectedFactor {
				t.Errorf("expected factor %f, got %f", tt.expectedFactor, factor)
			}
		})
	}
}

// Real product names found while auditing unit extraction against live store results.
func TestExtractUnitRealNames(t *testing.T) {
	tests := []struct {
		name           string
		prod           products.ExtendedSchema
		expectedUnit   string
		expectedFactor float64
	}{
		{
			name:           "A letter right after the number is not a unit (7 Up)",
			prod:           products.ExtendedSchema{Name: "Gaseosa 7 Up Sin Azucar 1.5lt", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 1.5,
		},
		{
			name:           "A grade number followed by a word is not a size (00000 Carrefour)",
			prod:           products.ExtendedSchema{Name: "Arroz largo fino 00000 Carrefour Classic en bolsa 1 kg."},
			expectedUnit:   "KG",
			expectedFactor: 1,
		},
		{
			name:           "A grade number followed by a word is not a size (00000 Cuquets)",
			prod:           products.ExtendedSchema{Name: "Arroz Integral 00000 Cuquets 1 Kg."},
			expectedUnit:   "KG",
			expectedFactor: 1,
		},
		{
			name:           "A number cannot start inside another number or word (N28 Lucchetti)",
			prod:           products.ExtendedSchema{Name: "Fideos tirabuzon N28 Lucchetti 500 g."},
			expectedUnit:   "KG",
			expectedFactor: 0.5,
		},
		{
			name:           "Reads a size glued to a standalone X (X170g)",
			prod:           products.ExtendedSchema{Name: "Galletitas Chocolinas X170g", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 0.17,
		},
		{
			name:           "Reads a size glued to a standalone X (X400ml)",
			prod:           products.ExtendedSchema{Name: "Shampoo Dove Hidratacion X400ml", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 0.4,
		},
		{
			name:           "Multiplies a glued multipack (24x285gr)",
			prod:           products.ExtendedSchema{Name: "Ens Atun Verde La Campagnola 24x285gr", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 6.84,
		},
		{
			name:           "Liquid size times count multiplies (473 Ml x 6 Un)",
			prod:           products.ExtendedSchema{Name: "Cerveza Amber Lager 473 Ml x 6 Un Patagonia", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 2.838,
		},
		{
			name:           "Liquid size times count multiplies (473 Cc x 6 Un)",
			prod:           products.ExtendedSchema{Name: "Cerveza Vera Ipa 473 Cc x 6 Un Patagonia", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 2.838,
		},
		{
			name:           "Weights are not multiplied by a count, it is ambiguous (100 Grs x 50 Un is the total)",
			prod:           products.ExtendedSchema{Name: "Mate Cocido 100 Grs x 50 Un Nobleza Gaucha", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 0.1,
		},
		{
			name:           "Recognizes POR KG",
			prod:           products.ExtendedSchema{Name: "Queso Cremón Cremoso Paquete Por Kg"},
			expectedUnit:   "KG",
			expectedFactor: 1,
		},
		{
			name:           "Recognizes POR KILO",
			prod:           products.ExtendedSchema{Name: "Queso Cremoso Cuisine & Co Por Kilo"},
			expectedUnit:   "KG",
			expectedFactor: 1,
		},
		{
			name:           "Still reads the usual spellings (Lts)",
			prod:           products.ExtendedSchema{Name: "Aceite de Girasol 1,5 Lts Natura", Unit: "un"},
			expectedUnit:   "LT",
			expectedFactor: 1.5,
		},
		{
			name:           "Still reads grams written as Grs",
			prod:           products.ExtendedSchema{Name: "Oblea Leche 4 Fingers 41.5 Grs Kitkat", Unit: "un"},
			expectedUnit:   "KG",
			expectedFactor: 0.0415,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unit, factor := ExtractUnit(tt.prod)
			if unit != tt.expectedUnit {
				t.Errorf("expected unit %s, got %s", tt.expectedUnit, unit)
			}
			if diff := factor - tt.expectedFactor; diff > 1e-9 || diff < -1e-9 {
				t.Errorf("expected factor %f, got %f", tt.expectedFactor, factor)
			}
		})
	}
}

// Names seen on the live site on 2026-12-31 with a wrong unit price, plus the look-alikes that must not change.
func TestExtractUnitPacks(t *testing.T) {
	tests := []struct {
		title          string
		expectedUnit   string
		expectedFactor float64
	}{
		{"cerveza PATAGONIA 24.7 473cc 6un - PCK-6", "LT", 2.838},
		{"cerveza STELLA ARTOIS Rubia 710cc 4un -", "LT", 2.84},
		{"cerveza STELLA ARTOIS 0.0% 473cc sixpack", "LT", 2.838},
		{"Cerveza Quilmes 6 x 473 ml", "LT", 2.838},
		{"Combo Gaseosas Coca Cola Zero 1,75Lt & Lima Limon Sprite 1,75 Lt.", "LT", 3.5},
		{"Yogur Entero Frutilla Tregar125g", "KG", 0.125},

		{"Cerveza Heineken Premium 473 Ml Six Pack", "LT", 2.838},
		{"Cerveza Pack De 4 Unidades X 330 Ml Peroni", "LT", 1.32},
		{"Combo Dúo Gaseosa Coca Cola Original 1.75 L Y Sprite 1.75 L", "LT", 3.5},
		{"Combo Gaseosas Regular Y Zero Coca Cola 3,5 Lt.", "LT", 3.5},
		{"Shampoo Dove 400 Ml + Acondicionador 200 Ml", "LT", 0.6},
		{"Shampoo Dove 400 Ml + Jabon 90 Gr", "LT", 0.4},
		{"Jabón En Barra Lux Rosas Francesas Multipack 3X120 Gr.", "KG", 0.36},
		{"Jabon en Barra LUX Jazmin Cremoso Multipack x3 120 Gr.", "KG", 0.36},
		{"Jabón de Tocador Original 90 Grs x 3 Un Dove", "KG", 0.27},
		{"Jabón En Barra Lux Jazmín Cremoso 3u 120g", "KG", 0.36},
		{"Jabón En Barra Jazmín Cremoso 3 Un X 120 Grs Lux", "KG", 0.36},
		{"Jabón En Barra Rosas Francesas Multipack 120 Grs X 3 Un Lux", "KG", 0.36},
		{"Jabon Blanco Check 2 Un", "UN", 2},
		{"Jabón En Barra Ala Ecolavado 200 Gr", "KG", 0.2},
		{"Jabon Líquido Evolution Quitamanchas Dp 800ml", "LT", 0.8},
		{"Te Común La Virginia 25saq", "UN", 25},
		{"Té Taragui Internacional 50 Saquitos", "UN", 50},
		{"Te La Virginia Limon 20 Sobre", "UN", 20},

		{"Papel Higiénico Simple Hoja 30 mts 4 Ud.", "MT", 120},
		{"Papel Higienico Simple Hoja 80mts 4 Ud.", "MT", 320},
		{"Papel Higienico Elegante Simple Hoja 30 M 6 U", "MT", 180},
		{"Papel Higienico Campanita Soft Simple Hoja 4 U 30 Mt", "MT", 120},
		{"Papel Higienico Triple Hoja 4 Uni X 30mt", "MT", 120},
		{"Papel Higienico Simple Hoja 4x30 M Family Care", "MT", 120},
		{"Papel Higienico Simple Hoja 4 X 80 M Elegante", "MT", 320},
		{"Papel higiénico hoja simple Carrefour Essential 4 x 30 mts", "MT", 120},
		{"Papel higiénico hoja simple Carrefour Essential x4 80 mts.", "MT", 320},
		{"Papel Higienico Triple Hoja Soft & Strong 4x30m Elite", "MT", 120},
		{"Papel Higiénico Campanita Hoja Simple 4 U", "UN", 4},
		{"Papel Higienico Felpita Doble Hoja 4x20", "", 1},

		{"Rollo de Cocina Doble Hoja 180 Un x 3 Un Felpita", "UN", 3},
		{"Rollo De Cocina Golf 3 Ud. 40 Mt.", "UN", 3},
		{"Rollo de Cocina Doble Hoja 360 Paños x 3 Un Elegante", "UN", 3},

		{"Cerveza 1890 Quilmes 354 Ml.", "LT", 0.354},
		{"Cerveza Pure Gold X 330 Ml Stella Artois", "LT", 0.33},
		{"Leche Infantil Nutrilon 3 x 800 g", "KG", 0.8},
		{"Galletitas De Agua Traviata 540 G Pack 5u", "KG", 0.54},
		{"Galletitas Pepitos Con Chips De Chocolate 357 Gr Pack X 3 U De 119 Gr", "KG", 0.357},
		{"Galletitas Rellenas Con Crema Sabor Original 354 Gr X 3 Un Oreo", "KG", 0.354},
		{"Huevos Color 6 Un Cuisine & Co", "UN", 6},
		{"Galletitas Pepitas De Batata", "", 1},
		{"Sarten 4 Huevos Multiflon", "", 1},
		{"Jabon en Barra Lux Manzanilla 90 grs", "KG", 0.09},
		{"Alfajor Negro X 45 Gr Entre Dos", "KG", 0.045},
		{"Alfajor Terrabusi Chocolate Clásico 300 Gr - 6 U", "KG", 0.3},
		{"Té Negro 100 Grs x 50 Un La Virginia", "KG", 0.1},
		{"Té Green Hills Saquitos 200 Gr", "KG", 0.2},
		{"Te Manzanilla X 25 Un Cuisine & Co", "UN", 25},
		{"Atún Desmenuzado En Agua Y En Aceite 120 Gr Maxima Mp", "KG", 0.12},
		{"Jabón de Tocador Karité y Vainilla 90 Grs Dove", "KG", 0.09},
		{"Bolsitas Para Te -infusiones -80x100- Pack 50u -compostable", "UN", 50},
		{"Yogurtera Eléctrica Gadnic 1,52 L 25W Con Bowl De Vidrio 800 Ml Y 4 Frascos De 180 Ml Acero Inoxidable", "LT", 1.52},
		{"Leche Descremada 1% x 1 L", "LT", 1},
		{"Gaseosa 7 Up 500 ml x 12 un", "LT", 6},
		{"Fideos Spaghetti Nº5 x 500 g", "KG", 0.5},
		{"", "", 1},
	}

	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			unit, factor := ExtractUnit(products.ExtendedSchema{Name: tt.title})
			if unit != tt.expectedUnit {
				t.Errorf("expected unit %s, got %s", tt.expectedUnit, unit)
			}
			if diff := factor - tt.expectedFactor; diff > 1e-9 || diff < -1e-9 {
				t.Errorf("expected factor %f, got %f", tt.expectedFactor, factor)
			}
		})
	}
}
