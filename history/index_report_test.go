package history

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// storeWithMilk records the same milk in three stores every day from October to December, going
// up 10% on the first day of each month.
func storeWithMilk(t *testing.T) *testStore {
	t.Helper()
	ts := newTestStore(t)
	start := time.Date(2026, 10, 9, 15, 0, 0, 0, time.UTC)
	for day := start; day.Before(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); day = day.AddDate(0, 0, 1) {
		price := 1000.0
		for m := day.Month(); m > time.October; m-- {
			price *= 1.1
		}
		ts.advance(day.Sub(ts.now()))
		var items []Item
		for i, source := range []string{"carrefour", "disco", "vea", "co-jumbo"} {
			items = append(items, Item{Source: source, ID: "1", Name: "Leche entera 1 L", Unit: "LT", UnitFactor: 1,
				Price: price + float64(i*100)*price/1000})
		}
		record(t, ts, items...)
	}
	return ts
}

func TestIndexReportReadsTheLiveDatabase(t *testing.T) {
	ts := storeWithMilk(t)

	report, err := IndexReport(ts.path, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Leche entera 1 L (3 de 6 cadenas)", "2026-11 1100.00", "2026-12", "+10.0", "== Solo alimentos"} {
		if !strings.Contains(report, want) {
			t.Errorf("expected %q in the report:\n%s", want, report)
		}
	}
	if strings.Contains(report, "leche                co-jumbo") {
		t.Error("another country must not be in the basket")
	}

	// The store can still write: the report must not hold the database.
	record(t, ts, Item{Source: "disco", ID: "2", Name: "Otra leche", Price: 10})
}

func TestIndexReportUsesTheGivenBasket(t *testing.T) {
	ts := storeWithMilk(t)
	basket := `[{"item":"leche","source":"disco","id":"1"}]`

	report, err := IndexReport(ts.path, basket)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(report, "de 6 cadenas") || !strings.Contains(report, "solo 1 cadenas") {
		t.Fatalf("expected only the given product:\n%s", report)
	}
}

func TestIndexReportFailsWithoutBreaking(t *testing.T) {
	if _, err := IndexReport(filepath.Join(t.TempDir(), "missing.db"), ""); err == nil {
		t.Error("expected an error without a database")
	}
	if _, err := IndexReport(newTestStore(t).path, ""); err == nil {
		t.Error("expected an error with an empty database")
	}
	if _, err := IndexReport(storeWithMilk(t).path, "not json"); err == nil {
		t.Error("expected an error with a broken basket")
	}
}
