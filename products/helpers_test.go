package products

import "testing"

func names(list []Schema) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = p.Name
	}
	return out
}

func TestFilterTreatsHyphensAsSpaces(t *testing.T) {
	list := []Schema{
		{ID: "1", Name: "Gaseosa Coca Cola 2,25 L"},
		{ID: "2", Name: "Gaseosa Coca-Cola Zero 1,5 L"},
		{ID: "3", Name: "Galletitas Tipo Cracker"},
	}

	for _, query := range []string{"coca cola", "coca-cola"} {
		got := Filter(list, query)
		if len(got) != 2 {
			t.Fatalf("query %q: expected 2 matches, got %v", query, names(got))
		}
	}
}

func TestFilterDropsUnrelatedProducts(t *testing.T) {
	list := []Schema{{ID: "1", Name: "Galletitas Tipo Cracker"}}

	if got := Filter(list, "aceite"); len(got) != 0 {
		t.Fatalf("expected no match, got %v", names(got))
	}
}

func TestFilterKeepsNearlyIdenticalNames(t *testing.T) {
	list := []Schema{
		{ID: "1", Name: "Oreo"},
		{ID: "2", Name: "Leche 1L"},
		{ID: "3", Name: "Leche Entera La Serenisima 1 L"},
	}

	if got := Filter(list, "oreo"); len(got) != 1 {
		t.Fatalf("expected the exact name to be kept, got %v", names(got))
	}
	if got := Filter(list, "leche"); len(got) != 2 {
		t.Fatalf("expected both milk products, got %v", names(got))
	}
}

func TestSortLeavesProductsWithoutUnitLast(t *testing.T) {
	list := []Schema{
		{Name: "Galletitas Pepitas De Batata", UnitPrice: 4490},
		{Name: "Galletitas Traviata 108g", UnitPrice: 9259, Unit: "KG"},
		{Name: "Galletitas Pepas 500 Gr", UnitPrice: 4790, Unit: "KG"},
	}

	got := names(Sort(list))
	want := []string{"Galletitas Pepas 500 Gr", "Galletitas Traviata 108g", "Galletitas Pepitas De Batata"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
}
