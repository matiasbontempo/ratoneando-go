package history

import (
	"context"
	"math"
	"testing"
	"time"

	"ratoneando/inflation"
)

func TestInflationOfTheLastFinishedMonth(t *testing.T) {
	lastInflation.Store(nil)
	t.Cleanup(func() { lastInflation.Store(nil) })
	ts := newTestStore(t)

	// The name says 1 L, although it was recorded as something else.
	milk := func(source string, price float64) Item {
		return Item{Source: source, ID: "1", Name: "Leche Entera 1 Lt", Unit: "UN", UnitFactor: 1, Price: price}
	}
	for ts.clock = time.Date(2026, 11, 1, 15, 0, 0, 0, time.UTC); ts.clock.Before(time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)); ts.advance(24 * time.Hour) {
		price := 1000.0
		if ts.clock.Month() != time.November {
			price = 1100
		}
		record(t, ts, milk("disco", price), milk("carrefour", price), milk("farmacity", 5*price))
	}

	// 11 at night of 31 December in Argentina: November is the last one that is over.
	if err := workOutInflation(context.Background(), ts.path, time.Date(2027, 1, 1, 2, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if got := lastInflation.Load().Month; got != "2026-11" {
		t.Fatalf("expected November, got %s", got)
	}

	now := time.Date(2027, 1, 1, 4, 0, 0, 0, time.UTC)
	if err := workOutInflation(context.Background(), ts.path, now); err != nil {
		t.Fatal(err)
	}
	month := lastInflation.Load()
	if month.Month != "2026-12" || month.Raton.Products != 2 || math.Abs(month.Raton.Change-10) > 0.001 {
		t.Fatalf("unexpected month %+v", month)
	}
	// It is the only product, so it can't speak for the rest.
	if Inflation(now.AddDate(0, 0, 3)) != nil {
		t.Error("a month with problems must not be shown")
	}
}

func TestInflationWaitsADay(t *testing.T) {
	t.Cleanup(func() { lastInflation.Store(nil) })
	month := goodMonth("2026-12")
	lastInflation.Store(&month)

	for _, c := range []struct {
		name  string
		now   time.Time
		shown bool
	}{
		{"the day it is worked out", time.Date(2027, 1, 1, 20, 0, 0, 0, argentina), false},
		{"the day after", time.Date(2027, 1, 2, 0, 1, 0, 0, argentina), true},
		{"until the end of the month", time.Date(2027, 2, 1, 23, 0, 0, 0, argentina), true},
		{"when the next one should be there", time.Date(2027, 2, 2, 1, 0, 0, 0, argentina), false},
	} {
		if got := Inflation(c.now) != nil; got != c.shown {
			t.Errorf("%s: expected shown=%v", c.name, c.shown)
		}
	}
}

// goodMonth is one with nothing wrong in it.
func goodMonth(name string) inflation.Month {
	month := inflation.Month{Month: name}
	month.Raton = inflation.Index{Change: 1, Low: 0, High: 2, Parts: make([]inflation.Part, 30)}
	month.Food = inflation.Index{Change: 1, Low: 0, High: 2}
	for _, group := range []string{
		"Pan, harinas y pastas", "Carnes y fiambres", "Pescados", "Lácteos y huevos", "Aceites y manteca", "Frutas",
		"Verduras", "Azúcar y dulces", "Condimentos y otros", "Café, té y yerba", "Bebidas sin alcohol",
	} {
		month.Food.Parts = append(month.Food.Parts, inflation.Part{Name: group})
	}
	return month
}
