package inflation

import "testing"

func item(t *testing.T, id string) Item {
	t.Helper()
	found, ok := itemByID(id)
	if !ok {
		t.Fatalf("no item %q", id)
	}
	return found
}

// Names as the stores publish them, seen on ratoneando.ar on 31 December 2026.
func TestItemsMatchRealProductNames(t *testing.T) {
	cases := []struct {
		item    string
		name    string
		unit    string
		factor  float64
		matches bool
	}{
		{"leche", "Leche Entera Check Larga Vida 1 L", "LT", 1, true},
		{"leche", "Leche Uat Entera Sachet X 1 L Cuisine & Co", "LT", 1, true},
		{"leche", "Leche entera larga vida Las tres niñas 1 l.", "LT", 1, true},
		{"leche", "Leche En Polvo Entera 400 Grs Cuisine & Co", "KG", 0.4, false},
		{"leche_en_polvo", "Leche en Polvo Entera Instantánea Plus 800 Grs Purisima", "KG", 0.8, true},
		{"gaseosa", "Gaseosa Coca-cola Sabor Original 2.25 L", "LT", 2.25, true},
		{"gaseosa", "Gaseosa Coca Cola Sabor Original Menos Azúcares 2,25 L", "LT", 2.25, true},
		{"gaseosa", "Gaseosa Coca-Cola Zero 2.25 Lt.", "LT", 2.25, false},
		{"gaseosa", "Combo Gaseosas Regular Y Zero Coca Cola 3,5 Lt.", "LT", 3.5, false},
		{"gaseosa", "Gaseosa Coca-cola Sabor Original 354 Ml", "LT", 0.354, false},
	}
	for _, c := range cases {
		if got := item(t, c.item).Matches(Product{Name: c.name, Unit: c.unit, UnitFactor: c.factor}); got != c.matches {
			t.Errorf("%s vs %q: expected %v", c.item, c.name, c.matches)
		}
	}
}

func TestBasketIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, item := range Items {
		if seen[item.ID] || item.Name == "" || len(item.Include) == 0 || item.Min <= 0 || item.Max < item.Min {
			t.Errorf("bad item %+v", item)
		}
		seen[item.ID] = true
	}
	if len(Items) != 40 {
		t.Errorf("expected 40 items, got %d", len(Items))
	}
}

func TestProposeTakesTheBestCoveredProductAndNeedsThreeChains(t *testing.T) {
	leche := func(source, id string) Product {
		return Product{Source: source, ID: id, Name: "Leche Entera 1 L", Unit: "LT", UnitFactor: 1}
	}
	products := []Product{
		leche("disco", "a"), leche("disco", "b"), leche("jumbo", "a"), leche("vea", "a"), leche("farmacity", "a"),
		{Source: "disco", ID: "m", Name: "Manteca 200 g", Unit: "KG", UnitFactor: 0.2},
	}
	readings := join(
		daily("disco", "a", "2026-10-09", "2026-10-20", 1000), daily("disco", "b", "2026-10-09", "2026-12-31", 1000),
		daily("jumbo", "a", "2026-10-09", "2026-12-31", 1000), daily("vea", "a", "2026-10-09", "2026-12-31", 1000),
		daily("farmacity", "a", "2026-10-09", "2026-12-31", 1000), daily("disco", "m", "2026-10-09", "2026-12-31", 1000))
	options := DefaultOptions(until)

	entries := Propose(Candidates(products, readings, options), options)

	if len(entries) != 3 || entries[0].Source != "disco" || entries[0].ID != "b" {
		t.Fatalf("unexpected proposal %+v", entries)
	}
	if relevant := Relevant(products); len(relevant) != 5 {
		t.Fatalf("a pharmacy is not part of the index, got %+v", relevant)
	}
}
