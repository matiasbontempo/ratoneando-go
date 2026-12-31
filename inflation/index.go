package inflation

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Argentina has no daylight saving time. Months are cut on local days, not on UTC days.
var argentina = time.FixedZone("ART", -3*60*60)

const dateLayout = "2006-01-02"

// Reading is one recorded price.
type Reading struct {
	Source string
	ID     string
	TS     int64 // unix seconds
	Price  float64
}

// Entry says which store product stands for an item, and since when. A replaced product keeps its
// entry with To set, and the new one starts with From.
type Entry struct {
	Item   string `json:"item"`
	Source string `json:"source"`
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	From   string `json:"from,omitempty"` // first day it counts, YYYY-MM-DD
	To     string `json:"to,omitempty"`   // last day it counts
}

type Options struct {
	From         time.Time // readings before this moment are ignored
	Until        time.Time // the end of the data, usually now
	MinStores    int       // an item needs this many stores with a price in both months
	MinDays      int       // a product needs this many days with a known price to have a monthly price
	MaxGapDays   int       // a price is carried forward this many days after the last reading
	MinCoverage  float64   // share of the items needed to publish a month
	MinWeeks     int       // weeks of data needed to publish anything
	LowRelative  float64   // a store's monthly change outside [Low, High] is dropped and reported
	HighRelative float64
}

func DefaultOptions(until time.Time) Options {
	return Options{
		// The Vea scraper recorded Jumbo's prices, and Farmacity's were stored as Disco's, until the
		// night of 7 to 8 October 2026.
		From:         time.Date(2026, 10, 9, 0, 0, 0, 0, argentina),
		Until:        until,
		MinStores:    3,
		MinDays:      7,
		MaxGapDays:   14,
		MinCoverage:  0.8,
		MinWeeks:     8,
		LowRelative:  0.5,
		HighRelative: 2.0,
	}
}

// Month is one point of the series.
type Month struct {
	Month         string   `json:"month"`
	Average       float64  `json:"average"`       // index, base 100
	AverageChange float64  `json:"averageChange"` // percent versus the previous month
	Raton         float64  `json:"raton"`
	RatonChange   float64  `json:"ratonChange"`
	Saving        float64  `json:"saving"` // percent saved by buying each item at its cheapest store
	Items         int      `json:"items"`  // items behind the change
	BasketItems   int      `json:"basketItems"`
	Complete      bool     `json:"complete"` // the month is over
	Publishable   bool     `json:"publishable"`
	WhyNot        []string `json:"whyNot,omitempty"`
}

// ItemChange is the audit line of one item in one month.
type ItemChange struct {
	Month   string   `json:"month"`
	Item    string   `json:"item"`
	Stores  []string `json:"stores"`
	Average float64  `json:"average"` // price relative, 1.03 is +3%
	Raton   float64  `json:"raton"`
}

// Dropped is something left out of a month, and why.
type Dropped struct {
	Month  string `json:"month"`
	Item   string `json:"item"`
	Source string `json:"source,omitempty"`
	Reason string `json:"reason"`
}

type Report struct {
	Months  []Month      `json:"months"`
	Changes []ItemChange `json:"changes"`
	Dropped []Dropped    `json:"dropped"`
}

func geomean(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sum := 0.0
	for _, v := range values {
		sum += math.Log(v)
	}
	return math.Exp(sum / float64(len(values)))
}

func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func startOfDay(t time.Time) time.Time {
	t = t.In(argentina)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, argentina)
}

type key struct{ source, id string }

// dailyPrices gives one price per local day: the last one read that day, or the last known one if
// it is not older than maxGap days. Days without a trustworthy price are left out.
func dailyPrices(readings []Reading, options Options) map[string]float64 {
	sorted := append([]Reading(nil), readings...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].TS < sorted[j].TS })

	days := map[string]float64{}
	next := 0
	var last Reading
	for date := startOfDay(options.From); date.Before(options.Until); date = date.AddDate(0, 0, 1) {
		end := date.AddDate(0, 0, 1).Unix()
		for next < len(sorted) && sorted[next].TS < end {
			if sorted[next].TS >= options.From.Unix() && sorted[next].Price > 0 {
				last = sorted[next]
			}
			next++
		}
		if last.Price == 0 {
			continue
		}
		age := int(date.Sub(startOfDay(time.Unix(last.TS, 0))).Hours() / 24)
		if age <= options.MaxGapDays {
			days[date.Format(dateLayout)] = last.Price
		}
	}
	return days
}

// monthlyPrices is the median of the daily unit prices of each month with enough days.
func monthlyPrices(entry Entry, days map[string]float64, unitFactor float64, minDays int) map[string]float64 {
	if unitFactor <= 0 {
		unitFactor = 1
	}
	byMonth := map[string][]float64{}
	for date, price := range days {
		if (entry.From != "" && date < entry.From) || (entry.To != "" && date > entry.To) {
			continue
		}
		byMonth[date[:7]] = append(byMonth[date[:7]], price/unitFactor)
	}

	months := map[string]float64{}
	for month, prices := range byMonth {
		if len(prices) >= minDays {
			months[month] = median(prices)
		}
	}
	return months
}

type quote struct {
	source string
	before float64
	now    float64
}

// Compute builds the chained index. Every monthly change compares the same product of the same
// store in both months, so a new, missing or replaced product never counts as a price change.
func Compute(entries []Entry, products []Product, readings []Reading, options Options) (Report, error) {
	factors := map[key]float64{}
	for _, p := range products {
		factors[key{p.Source, p.ID}] = p.UnitFactor
	}
	byProduct := map[key][]Reading{}
	for _, r := range readings {
		k := key{r.Source, r.ID}
		byProduct[k] = append(byProduct[k], r)
	}

	type priced struct {
		Entry
		months map[string]float64
	}
	byItem := map[string][]priced{}
	first := ""
	for _, entry := range entries {
		if _, known := itemByID(entry.Item); !known {
			return Report{}, fmt.Errorf("unknown basket item %q", entry.Item)
		}
		k := key{entry.Source, entry.ID}
		months := monthlyPrices(entry, dailyPrices(byProduct[k], options), factors[k], options.MinDays)
		byItem[entry.Item] = append(byItem[entry.Item], priced{entry, months})
		for month := range months {
			if first == "" || month < first {
				first = month
			}
		}
	}

	items := make([]string, 0, len(byItem))
	for item := range byItem {
		items = append(items, item)
	}
	sort.Strings(items)

	report := Report{}
	if first == "" {
		return report, nil
	}

	saving := func(month string) float64 {
		var ratios []float64
		for _, item := range items {
			cheapest := map[string]float64{}
			for _, p := range byItem[item] {
				if price, ok := p.months[month]; ok {
					cheapest[p.Source] = price
				}
			}
			if len(cheapest) < options.MinStores {
				continue
			}
			prices, low := []float64{}, math.Inf(1)
			for _, price := range cheapest {
				prices = append(prices, price)
				low = math.Min(low, price)
			}
			ratios = append(ratios, low/geomean(prices))
		}
		if len(ratios) == 0 {
			return 0
		}
		return (1 - geomean(ratios)) * 100
	}

	start, _ := time.ParseInLocation("2006-01", first, argentina)
	report.Months = append(report.Months, Month{
		Month: first, Average: 100, Raton: 100, Saving: saving(first), BasketItems: len(items),
		Complete: true, WhyNot: []string{"mes base"},
	})

	enoughWeeks := options.Until.Sub(options.From).Hours()/24/7 >= float64(options.MinWeeks)

	for date := start.AddDate(0, 1, 0); date.Before(options.Until); date = date.AddDate(0, 1, 0) {
		month, previous := date.Format("2006-01"), date.AddDate(0, -1, 0).Format("2006-01")
		var averages, ratons []float64

		for _, item := range items {
			quotes := map[string]quote{}
			for _, p := range byItem[item] {
				before, hadBefore := p.months[previous]
				now, hasNow := p.months[month]
				if !hadBefore || !hasNow {
					continue
				}
				if relative := now / before; relative < options.LowRelative || relative > options.HighRelative {
					report.Dropped = append(report.Dropped, Dropped{month, item, p.Source,
						fmt.Sprintf("cambio fuera de rango: de %.2f a %.2f por unidad", before, now)})
					continue
				}
				quotes[p.Source] = quote{p.Source, before, now}
			}

			if len(quotes) < options.MinStores {
				report.Dropped = append(report.Dropped, Dropped{Month: month, Item: item,
					Reason: fmt.Sprintf("solo %d cadenas con precio en los dos meses", len(quotes))})
				continue
			}

			var relatives []float64
			var stores []string
			lowBefore, lowNow := math.Inf(1), math.Inf(1)
			for source, q := range quotes {
				stores = append(stores, source)
				relatives = append(relatives, q.now/q.before)
				lowBefore = math.Min(lowBefore, q.before)
				lowNow = math.Min(lowNow, q.now)
			}
			sort.Strings(stores)
			change := ItemChange{Month: month, Item: item, Stores: stores,
				Average: geomean(relatives), Raton: lowNow / lowBefore}
			report.Changes = append(report.Changes, change)
			averages = append(averages, change.Average)
			ratons = append(ratons, change.Raton)
		}

		// Without a single item there is nothing to chain, and a later month cannot skip the hole.
		if len(averages) == 0 {
			report.Dropped = append(report.Dropped, Dropped{Month: month, Reason: "sin datos: la serie se corta acá"})
			break
		}

		last := report.Months[len(report.Months)-1]
		average, raton := geomean(averages), geomean(ratons)
		point := Month{
			Month:         month,
			Average:       last.Average * average,
			AverageChange: (average - 1) * 100,
			Raton:         last.Raton * raton,
			RatonChange:   (raton - 1) * 100,
			Saving:        saving(month),
			Items:         len(averages),
			BasketItems:   len(items),
			Complete:      !date.AddDate(0, 1, 0).After(options.Until),
		}
		if previous == first && options.From.After(start) {
			point.WhyNot = append(point.WhyNot, "el mes base no está completo")
		}
		if !point.Complete {
			point.WhyNot = append(point.WhyNot, "el mes no terminó")
		}
		if float64(point.Items) < options.MinCoverage*float64(point.BasketItems) {
			point.WhyNot = append(point.WhyNot, fmt.Sprintf("%d de %d productos, hace falta el %.0f%%",
				point.Items, point.BasketItems, options.MinCoverage*100))
		}
		if !enoughWeeks {
			point.WhyNot = append(point.WhyNot, fmt.Sprintf("menos de %d semanas de datos", options.MinWeeks))
		}
		point.Publishable = len(point.WhyNot) == 0
		report.Months = append(report.Months, point)
	}

	return report, nil
}

// OnlyFood keeps the entries of the food and beverage items.
func OnlyFood(entries []Entry) []Entry {
	var food []Entry
	for _, entry := range entries {
		if item, ok := itemByID(entry.Item); ok && item.Food {
			food = append(food, entry)
		}
	}
	return food
}
