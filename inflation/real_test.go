package inflation

import (
	"bufio"
	"compress/gzip"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The recorded prices are not in the repository. With a copy of them (INFLATION_PRICES), this checks
// that the numbers already published come out the same. One product per line: source, id, unit, size,
// name and its prices, as "day=price", or only "day" when the price is the one of before.
func TestThePublishedMonths(t *testing.T) {
	path := os.Getenv("INFLATION_PRICES")
	if path == "" {
		t.Skip("INFLATION_PRICES is not set")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zip, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(zip)
	lines.Buffer(nil, 1<<20)
	lines.Scan()
	first, err := time.ParseInLocation("2006-01-02", lines.Text(), argentina)
	if err != nil {
		t.Fatal(err)
	}

	var products []Product
	for lines.Scan() {
		f := strings.Split(lines.Text(), "\t")
		size, _ := strconv.ParseFloat(f[3], 64)
		p := Product{Source: f[0], ID: f[1], Unit: f[2], Size: size, Name: f[4]}
		price := 0.0
		for _, seen := range strings.Fields(f[5]) {
			day, changed, isNew := strings.Cut(seen, "=")
			if isNew {
				price, _ = strconv.ParseFloat(changed, 64)
			}
			n, _ := strconv.Atoi(day)
			p.Prices = append(p.Prices, DayPrice{DayOf(first) + n, price})
		}
		products = append(products, p)
	}

	// November was worked out at the end of December, with the products seen until then.
	until := DayOf(time.Date(2026, 12, 31, 0, 0, 0, 0, argentina))
	for _, want := range []struct {
		month       time.Month
		raton, food float64
	}{{time.November, 0.6, -0.1}, {time.December, 1.7, 0.5}} {
		got := compute(products, time.Date(2026, want.month, 1, 0, 0, 0, 0, argentina), DayOf(Start), until)
		t.Logf("%s raton %.2f (%.2f to %.2f, %d products) food %.2f (%.2f to %.2f, %d products) %v", got.Month,
			got.Raton.Change, got.Raton.Low, got.Raton.High, got.Raton.Products,
			got.Food.Change, got.Food.Low, got.Food.High, got.Food.Products, got.Problems())
		for _, part := range append(got.Raton.Parts[:12:12], got.Food.Parts...) {
			t.Logf("  %-26s %6.1f%%  weighs %4.1f%%  adds %5.2f", part.Name, part.Change, part.Weight, part.Change*part.Weight/100)
		}
		if math.Abs(got.Raton.Change-want.raton) > 0.05 || math.Abs(got.Food.Change-want.food) > 0.05 {
			t.Errorf("%s: expected %.1f and %.1f", got.Month, want.raton, want.food)
		}
	}
}
