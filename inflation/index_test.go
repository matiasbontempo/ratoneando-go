package inflation

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

var december = time.Date(2026, 12, 1, 0, 0, 0, 0, argentina)

// steady is a product seen every day, with one price in November and another in December.
func steady(source, name, unit string, size, november, december float64) Product {
	p := Product{Source: source, ID: source + name, Name: name, Unit: unit, Size: size}
	first, change, last := time.Date(2026, 11, 1, 0, 0, 0, 0, argentina), DayOf(time.Date(2026, 12, 1, 0, 0, 0, 0, argentina)), DayOf(time.Date(2026, 12, 31, 0, 0, 0, 0, argentina))
	for day := DayOf(first); day <= last; day++ {
		price := november
		if day >= change {
			price = december
		}
		p.Prices = append(p.Prices, DayPrice{day, price})
	}
	return p
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.001 {
		t.Errorf("%s: expected %.3f, got %.3f", what, want, got)
	}
}

func TestEveryProductWeighsWhatItIsSearched(t *testing.T) {
	month := Compute([]Product{
		steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 1100),
		steady("carrefour", "Manteca 200 Grs", "KG", 0.2, 3000, 3000),
	}, december)

	var milk, butter float64
	for _, k := range basket.Raton {
		switch k.Name {
		case "Leche":
			milk = k.Weight
		case "Manteca":
			butter = k.Weight
		}
	}
	near(t, "change", month.Raton.Change, percent(math.Log(1.1)*milk/(milk+butter)))
	if month.Month != "2026-12" || month.Raton.Products != 2 || month.Raton.Parts[0].Name != "Leche" {
		t.Errorf("unexpected month %+v", month)
	}
	near(t, "milk", month.Raton.Parts[0].Change, 10)
}

func TestTheStoresOfOneOwnerCountAsOne(t *testing.T) {
	month := Compute([]Product{
		steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
		steady("jumbo", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
		steady("vea", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
		steady("carrefour", "Leche Entera 1 Lt", "LT", 1, 1000, 1000),
	}, december)

	near(t, "raton", month.Raton.Change, percent(math.Log(1.2)/2))
	near(t, "food", month.Food.Change, percent(math.Log(1.2)/2))
}

func TestFoodNeedsMoreThanOneOwner(t *testing.T) {
	month := Compute([]Product{
		steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
		steady("jumbo", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
		steady("vea", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
	}, december)

	if len(month.Food.Parts) != 0 {
		t.Errorf("one owner is not enough: %+v", month.Food)
	}
}

func TestWhatIsLeftOut(t *testing.T) {
	onlyDecember := steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 1200)
	onlyDecember.Prices = onlyDecember.Prices[30:]
	barelySeen := steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 1200)
	barelySeen.Prices = append(barelySeen.Prices[:4:4], barelySeen.Prices[40:44]...)

	for name, product := range map[string]Product{
		"no price the month before": onlyDecember,
		"seen on few days":          barelySeen,
		"another product":           steady("disco", "Leche Entera 1 Lt", "LT", 1, 1000, 3000),
		"another size":              steady("disco", "Leche Entera 200 Ml", "LT", 0.2, 1000, 1200),
		"another kind":              steady("disco", "Leche De Coco 1 Lt", "LT", 1, 1000, 1200),
		"another store":             steady("farmacity", "Leche Entera 1 Lt", "LT", 1, 1000, 1200),
	} {
		if month := Compute([]Product{product}, december); month.Raton.Products != 0 {
			t.Errorf("%s: should be left out, got %+v", name, month.Raton)
		}
	}
}

func TestAPriceIsCarriedOnlyForAWhile(t *testing.T) {
	first := DayOf(december)
	if _, ok := monthPrice([]DayPrice{{first - 9, 100}}, first, first+30); ok {
		t.Error("six days are not a month")
	}
	if price, ok := monthPrice([]DayPrice{{first - 7, 100}}, first, first+30); !ok || math.Abs(math.Exp(price)-100) > 0.001 {
		t.Error("it was known for eight days of the month")
	}
}

// full has every product of the Ratón and every item of food, in two owners, changing the same.
func full(change float64) (products []Product) {
	for _, k := range basket.Raton {
		for _, source := range []string{"disco", "carrefour"} {
			products = append(products, steady(source, example(k), k.Unit, k.Min, 1000, 1000*change))
		}
	}
	for _, name := range []string{"Merluza Filet", "Manzana Roja x Kg", "Arvejas Lata", "Mermelada", "Aderezo Mostaza", "Te Negro", "Galletitas De Agua"} {
		for _, source := range []string{"disco", "jumbo", "carrefour"} {
			products = append(products, steady(source, name, "KG", 1, 1000, 1000*change))
		}
	}
	return products
}

// example is a name that the kind takes.
func example(k kind) string {
	for _, name := range []string{k.Name, "Gaseosa Coca Cola", "Aceite Girasol", "Atun Natural", "Jabon Liquido", "Cafe Molido", "Pollo", "Asado", "Agua Mineral", "Pan Lactal", "Papa Negra", "Crema De Leche", "Queso Crema", "Queso Cremoso"} {
		if k.matches(plainName(name)) {
			return name
		}
	}
	panic("no example for " + k.Name)
}

func TestAMonthIsShownOnlyIfItMakesSense(t *testing.T) {
	good := Compute(full(1.02), december)
	near(t, "raton", good.Raton.Change, 2)
	near(t, "food", good.Food.Change, 2)
	if len(good.Raton.Parts) != 30 {
		t.Fatalf("expected the 30 products, got %d", len(good.Raton.Parts))
	}
	good.Food.Parts = nil
	for _, g := range basket.Food {
		good.Food.Parts = append(good.Food.Parts, Part{Name: g.Name})
	}
	if problems := good.Problems(); len(problems) > 0 {
		t.Errorf("nothing is wrong with it: %v", problems)
	}

	for want, spoil := range map[string]func(*Month){
		"too much":      func(m *Month) { m.Raton.Change = 12 },
		"margin":        func(m *Month) { m.Food.High = m.Food.Low + 5 },
		"only 20":       func(m *Month) { m.Raton.Parts = m.Raton.Parts[:20] },
		"of its weight": func(m *Month) { m.Food.Parts = m.Food.Parts[2:] },
		"NaN":           func(m *Month) { m.Food.Change = math.NaN() },
	} {
		month := good
		spoil(&month)
		if problems := fmt.Sprint(month.Problems()); !strings.Contains(problems, want) {
			t.Errorf("expected a problem with %q, got %s", want, problems)
		}
	}
	if len(Compute(nil, december).Problems()) == 0 {
		t.Error("a month without prices can't be shown")
	}
}

func TestTheMarginIsAlwaysTheSame(t *testing.T) {
	products := append(full(1.02), steady("vea", "Leche Entera 1 Lt", "LT", 1, 1000, 1300))
	a, b := Compute(products, december), Compute(products, december)
	if a.Raton.Low != b.Raton.Low || a.Food.High != b.Food.High || a.Raton.Low >= a.Raton.High {
		t.Errorf("unexpected margins %+v %+v", a.Raton, b.Raton)
	}
}

func TestPlainName(t *testing.T) {
	if got := plainName("  Azúcar Común – Ñandú 1,5% (x Kg.) "); got != "azucar comun nandu 1,5% x kg." {
		t.Errorf("got %q", got)
	}
}
