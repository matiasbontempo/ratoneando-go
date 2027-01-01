package inflation

import (
	"math"
	"strings"
	"testing"
	"time"
)

var until = time.Date(2027, 1, 1, 0, 0, 0, 0, argentina)

func day(text string) time.Time {
	date, err := time.ParseInLocation(dateLayout, text, argentina)
	if err != nil {
		panic(err)
	}
	return date
}

// daily gives one reading per day at noon, both ends included.
func daily(source, id, from, to string, price float64) []Reading {
	var readings []Reading
	for date := day(from); !date.After(day(to)); date = date.AddDate(0, 0, 1) {
		readings = append(readings, Reading{source, id, date.Add(12 * time.Hour).Unix(), price})
	}
	return readings
}

func join(lists ...[]Reading) []Reading {
	var all []Reading
	for _, list := range lists {
		all = append(all, list...)
	}
	return all
}

func entry(item, source, id string) Entry { return Entry{Item: item, Source: source, ID: id} }

func compute(t *testing.T, entries []Entry, readings []Reading, options Options) Report {
	t.Helper()
	report, err := Compute(entries, nil, readings, options)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.01 {
		t.Fatalf("%s: expected %.3f, got %.3f", what, want, got)
	}
}

// milk is one item in three stores that costs a, b and c in October and November.
func milk(october, november [3]float64) ([]Entry, []Reading) {
	var entries []Entry
	var readings []Reading
	for i, source := range []string{"disco", "jumbo", "vea"} {
		entries = append(entries, entry("leche", source, "1"))
		readings = append(readings, daily(source, "1", "2026-10-09", "2026-10-31", october[i])...)
		readings = append(readings, daily(source, "1", "2026-11-01", "2026-11-30", november[i])...)
	}
	return entries, readings
}

func TestAverageAndRatonSeries(t *testing.T) {
	entries, readings := milk([3]float64{1000, 2000, 4000}, [3]float64{1100, 2000, 4000})
	options := DefaultOptions(day("2026-12-01"))

	report := compute(t, entries, readings, options)

	if len(report.Months) != 2 {
		t.Fatalf("expected October and November, got %+v", report.Months)
	}
	november := report.Months[1]
	// One store of three went up 10%: the average moves 1.1^(1/3), the cheapest price moves 10%.
	near(t, "average", november.Average, 100*math.Cbrt(1.1))
	near(t, "ratón", november.Raton, 110)
	// The cheapest is 1100 and the geometric mean of the three is cbrt(1100*2000*4000).
	near(t, "saving", november.Saving, (1-1100/math.Cbrt(1100*2000*4000))*100)
}

func TestSeriesIsChained(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})
	for _, source := range []string{"disco", "jumbo", "vea"} {
		readings = append(readings, daily(source, "1", "2026-12-01", "2026-12-31", 1210)...)
	}

	report := compute(t, entries, readings, DefaultOptions(until))

	near(t, "December index", report.Months[2].Average, 121)
	near(t, "December change", report.Months[2].AverageChange, 10)
	if !report.Months[2].Publishable {
		t.Fatalf("expected December to be publishable: %v", report.Months[2].WhyNot)
	}
}

func TestFirstChangeAgainstAPartialBaseIsNotPublishable(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})

	report := compute(t, entries, readings, DefaultOptions(day("2026-12-10")))

	if november := report.Months[1]; !november.Complete || november.Publishable {
		t.Fatalf("October only has data from the 9th, so November must not be published: %+v", november)
	}
}

func TestShortPromotionDoesNotMoveTheMonth(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1000, 1000, 1000})
	// A week at half price, later the same days, so it replaces that day's price.
	for date := day("2026-11-10"); date.Before(day("2026-11-17")); date = date.AddDate(0, 0, 1) {
		readings = append(readings, Reading{"disco", "1", date.Add(20 * time.Hour).Unix(), 600})
	}

	report := compute(t, entries, readings, DefaultOptions(day("2026-12-01")))

	near(t, "index", report.Months[1].Average, 100)
	near(t, "ratón", report.Months[1].Raton, 100)
}

func TestItemNeedsThreeStoresInBothMonths(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})
	entries = append(entries, entry("yerba", "disco", "9"), entry("yerba", "vea", "9"))
	readings = join(readings,
		daily("disco", "9", "2026-10-09", "2026-11-30", 5000), daily("vea", "9", "2026-10-09", "2026-11-30", 5000))

	report := compute(t, entries, readings, DefaultOptions(day("2026-12-01")))

	november := report.Months[1]
	near(t, "index", november.Average, 110)
	if november.Items != 1 || november.BasketItems != 2 {
		t.Fatalf("expected 1 of 2 items, got %+v", november)
	}
	if november.Publishable {
		t.Fatal("half of the basket is not enough to publish")
	}
	if len(report.Dropped) != 1 || report.Dropped[0].Item != "yerba" {
		t.Fatalf("expected the dropped item to be reported, got %+v", report.Dropped)
	}
}

func TestReplacedProductIsNotAPriceChange(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})
	// Disco's product disappears on 20 November and a much dearer one takes its place.
	readings = readings[:0]
	for _, source := range []string{"jumbo", "vea", "carrefour"} {
		entries = append(entries, entry("leche", source, "1"))
		readings = append(readings, daily(source, "1", "2026-10-09", "2026-10-31", 1000)...)
		readings = append(readings, daily(source, "1", "2026-11-01", "2026-12-31", 1100)...)
	}
	entries = []Entry{
		{Item: "leche", Source: "disco", ID: "old", To: "2026-11-19"},
		{Item: "leche", Source: "disco", ID: "new", From: "2026-11-20"},
		entry("leche", "jumbo", "1"), entry("leche", "vea", "1"), entry("leche", "carrefour", "1"),
	}
	readings = join(readings,
		daily("disco", "old", "2026-10-09", "2026-10-31", 1000), daily("disco", "old", "2026-11-01", "2026-11-19", 1100),
		daily("disco", "new", "2026-11-20", "2026-12-31", 1900))

	report := compute(t, entries, readings, DefaultOptions(until))

	near(t, "November", report.Months[1].Average, 110)
	near(t, "December", report.Months[2].Average, 110)
	if stores := report.Changes[1].Stores; len(stores) != 4 {
		t.Fatalf("expected the new product to count from December on, got %v", stores)
	}
}

func TestOutliersAreDroppedAndReported(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})
	entries = append(entries, entry("leche", "carrefour", "1"))
	readings = join(readings,
		daily("carrefour", "1", "2026-10-09", "2026-10-31", 1000), daily("carrefour", "1", "2026-11-01", "2026-11-30", 2500))

	report := compute(t, entries, readings, DefaultOptions(day("2026-12-01")))

	near(t, "index", report.Months[1].Average, 110)
	if len(report.Dropped) != 1 || report.Dropped[0].Source != "carrefour" {
		t.Fatalf("expected the outlier to be reported, got %+v", report.Dropped)
	}
}

func TestOldReadingsStopCounting(t *testing.T) {
	// One reading on 9 October: known until the 23rd, 14 days later, and not after.
	days := dailyPrices([]Reading{{"disco", "1", day("2026-10-09").Add(time.Hour).Unix(), 1000}}, DefaultOptions(until))

	if days["2026-10-23"] != 1000 {
		t.Fatal("expected the price to be carried 14 days")
	}
	if _, ok := days["2026-10-24"]; ok || len(days) != 15 {
		t.Fatalf("expected 15 days, got %d", len(days))
	}
}

func TestContaminatedDaysAreIgnored(t *testing.T) {
	days := dailyPrices([]Reading{{"vea", "1", day("2026-10-07").Add(12 * time.Hour).Unix(), 9999}}, DefaultOptions(until))
	if len(days) != 0 {
		t.Fatalf("readings from before the scraper fix must not count, got %v", days)
	}
}

func TestMonthsAreCutInArgentina(t *testing.T) {
	// 1 November 01:00 UTC is still 31 October in Argentina.
	at := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC).Unix()
	days := dailyPrices([]Reading{{"disco", "1", at, 1000}}, DefaultOptions(until))
	if days["2026-10-31"] != 1000 {
		t.Fatalf("expected the reading on 31 October, got %v", days)
	}
}

func TestUnfinishedMonthIsNotPublishable(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})

	report := compute(t, entries, readings, DefaultOptions(day("2026-11-20")))

	november := report.Months[1]
	if november.Complete || november.Publishable {
		t.Fatalf("expected an unfinished month, got %+v", november)
	}
}

func TestAMonthWithoutDataEndsTheSeries(t *testing.T) {
	entries, readings := milk([3]float64{1000, 1000, 1000}, [3]float64{1100, 1100, 1100})
	cut := day("2026-11-01").Unix()
	var holed []Reading
	for _, r := range readings {
		if r.TS < cut {
			holed = append(holed, r)
		}
	}
	for _, source := range []string{"disco", "jumbo", "vea"} {
		holed = append(holed, daily(source, "1", "2026-12-01", "2026-12-31", 2000)...)
	}
	options := DefaultOptions(until)
	options.MaxGapDays = 3

	report := compute(t, entries, holed, options)

	if len(report.Months) != 1 {
		t.Fatalf("expected the series to stop, got %+v", report.Months)
	}
}

func TestUnknownItemIsAnError(t *testing.T) {
	if _, err := Compute([]Entry{entry("caviar", "disco", "1")}, nil, nil, DefaultOptions(until)); err == nil {
		t.Fatal("expected an error")
	}
}

func TestNoDataGivesAnEmptyReport(t *testing.T) {
	report := compute(t, []Entry{entry("leche", "disco", "1")}, nil, DefaultOptions(until))
	if len(report.Months) != 0 || !strings.Contains(ReportText("x", report, true), "No hay ningún mes") {
		t.Fatalf("unexpected report %+v", report)
	}
}

func TestUnitPriceDecidesTheCheapest(t *testing.T) {
	// Per litre: 1500/1.5 = 1000 in Disco, 2400/2 = 1200 in the other two, though 1500 is also the lowest price tag.
	entries := []Entry{entry("agua", "disco", "1"), entry("agua", "jumbo", "1"), entry("agua", "vea", "1")}
	products := []Product{{Source: "disco", ID: "1", UnitFactor: 1.5}, {Source: "jumbo", ID: "1", UnitFactor: 2}, {Source: "vea", ID: "1", UnitFactor: 2}}
	readings := join(
		daily("disco", "1", "2026-10-09", "2026-10-31", 1500), daily("disco", "1", "2026-11-01", "2026-11-30", 1650),
		daily("jumbo", "1", "2026-10-09", "2026-11-30", 2400), daily("vea", "1", "2026-10-09", "2026-11-30", 2400))

	report, err := Compute(entries, products, readings, DefaultOptions(day("2026-12-01")))

	if err != nil {
		t.Fatal(err)
	}
	near(t, "ratón", report.Months[1].Raton, 110)
}
