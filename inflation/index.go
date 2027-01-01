package inflation

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"
)

// Argentina has no daylight saving time. Months are cut on local days, not on UTC days.
var argentina = time.FixedZone("ART", -3*60*60)

// Start is the first day with prices that can be trusted: until the night before, the Vea scraper
// recorded Jumbo's prices and Farmacity's were stored as Disco's.
var Start = time.Date(2026, 10, 9, 0, 0, 0, 0, argentina)

const (
	maxGapDays  = 14  // a price is carried forward this many days after it was last seen
	minDays     = 7   // days with a known price that a product needs to have a price for the month
	minSeenDays = 10  // days it has to be seen on, out of the last three months
	lowest      = 0.4 // a bigger change than these is an error or another product with the same code
	highest     = 2.5
)

// What a month needs to be shown without anyone looking at it first.
const (
	minRaton     = 27   // of its 30 products
	minFood      = 0.95 // of the weight of its groups
	maxChange    = 8.0  // percent
	maxMargin    = 4.0  // points between the low and the high
	marginRounds = 2000
)

// Product is one product of one store and its prices, one per day at most, from the oldest.
type Product struct {
	Source string
	ID     string
	Name   string
	Unit   string  // KG, LT, MT or UN
	Size   float64 // in that unit
	Prices []DayPrice
}

type DayPrice struct {
	Day   int // see DayOf
	Price float64
}

// DayOf numbers the local days.
func DayOf(t time.Time) int {
	return int((t.Unix() - 3*60*60) / (24 * 60 * 60))
}

// Part is what one product or group did in the month.
type Part struct {
	Name   string  `json:"name"`
	Change float64 `json:"change"` // percent
	Weight float64 `json:"weight"` // percent of the index
}

// Index is a change in percent, and between which values it would be 8 out of 10 times if the
// products had been others of the same kind.
type Index struct {
	Change   float64 `json:"change"`
	Low      float64 `json:"low"`
	High     float64 `json:"high"`
	Products int     `json:"products"` // compared in both months
	Parts    []Part  `json:"parts"`    // the ones that moved it the most first
}

// Month is how much prices changed from the average of the month before to the average of this one.
type Month struct {
	Month string `json:"month"` // YYYY-MM
	Raton Index  `json:"raton"` // what people search the most in Ratoneando
	Food  Index  `json:"food"`  // food and drinks without alcohol, with INDEC's weights
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func percent(logarithm float64) float64 { return (math.Exp(logarithm) - 1) * 100 }

// Problems says why a month should not be shown without looking at it first. Empty when it can be.
func (m Month) Problems() (problems []string) {
	if len(m.Raton.Parts) < minRaton {
		problems = append(problems, fmt.Sprintf("raton: only %d products with prices", len(m.Raton.Parts)))
	}
	weight, all := 0.0, 0.0
	byName := map[string]float64{}
	for _, g := range basket.Food {
		all += g.Weight
		byName[g.Name] = g.Weight
	}
	for _, part := range m.Food.Parts {
		weight += byName[part.Name]
	}
	if weight < minFood*all {
		problems = append(problems, fmt.Sprintf("food: only %.0f%% of its weight has prices", weight/all*100))
	}
	for name, index := range map[string]Index{"raton": m.Raton, "food": m.Food} {
		// Written so that what is not a number is a problem too.
		if !(math.Abs(index.Change) <= maxChange) {
			problems = append(problems, fmt.Sprintf("%s: %.1f%% is too much", name, index.Change))
		}
		if !(index.High-index.Low <= maxMargin) {
			problems = append(problems, fmt.Sprintf("%s: the margin is %.1f points", name, index.High-index.Low))
		}
	}
	sort.Strings(problems)
	return problems
}

// monthPrice is the logarithm of the average price over the days from first to last.
func monthPrice(prices []DayPrice, first, last int) (float64, bool) {
	sum, days, next := 0.0, 0, 0
	for day := first; day <= last; day++ {
		for next < len(prices) && prices[next].Day <= day {
			next++
		}
		if next == 0 || day-prices[next-1].Day > maxGapDays {
			continue
		}
		sum += math.Log(prices[next-1].Price)
		days++
	}
	if days < minDays {
		return 0, false
	}
	return sum / float64(days), true
}

// changes are the logarithms of how much each product changed, by store.
type changes map[string][]float64

// byOwner puts together the stores of the same owner, always in the same order, because the margin is
// drawn from them.
func (c changes) byOwner() (owners [][][]float64) {
	places := map[string]int{}
	for _, source := range slices.Sorted(maps.Keys(c)) {
		owner := Sources[source]
		place, known := places[owner]
		if !known {
			place = len(owners)
			places[owner] = place
			owners = append(owners, nil)
		}
		owners[place] = append(owners[place], c[source])
	}
	return owners
}

func (c changes) count() (n int) {
	for _, values := range c {
		n += len(values)
	}
	return n
}

// Compute compares the prices of a month with the ones of the month before, always the same product
// of the same store in both, so what is new or missing never counts as a change.
func Compute(products []Product, month time.Time) Month {
	return compute(products, month, DayOf(FirstDayNeeded(month)), DayOf(firstOf(month, 1))-1)
}

func firstOf(month time.Time, offset int) time.Time {
	return time.Date(month.Year(), month.Month()+time.Month(offset), 1, 0, 0, 0, 0, argentina)
}

// FirstDayNeeded is where the prices that Compute needs start.
func FirstDayNeeded(month time.Time) time.Time {
	first := firstOf(month, -2)
	if first.Before(Start) {
		return Start
	}
	return first
}

// compute counts on how many days a product was seen from seenFirst to seenLast.
func compute(products []Product, month time.Time, seenFirst, seenLast int) Month {
	before, now, after := DayOf(firstOf(month, -1)), DayOf(firstOf(month, 0)), DayOf(firstOf(month, 1))
	before = max(before, DayOf(Start))

	raton := make([]changes, len(basket.Raton))
	food := make([][]changes, len(basket.Food))
	for i := range raton {
		raton[i] = changes{}
	}
	for i, g := range basket.Food {
		food[i] = make([]changes, len(g.Items))
		for j := range food[i] {
			food[i][j] = changes{}
		}
	}

	for _, p := range products {
		seen := 0
		for _, price := range p.Prices {
			if price.Day >= seenFirst && price.Day <= seenLast {
				seen++
			}
		}
		if seen < minSeenDays || Sources[p.Source] == "" {
			continue
		}
		old, hadBefore := monthPrice(p.Prices, before, now-1)
		new, hasNow := monthPrice(p.Prices, now, after-1)
		if !hadBefore || !hasNow || new-old <= math.Log(lowest) || new-old >= math.Log(highest) {
			continue
		}

		plain := plainName(p.Name)
		for i, k := range basket.Raton {
			if k.hasSize(p) && k.matches(plain) {
				raton[i][p.Source] = append(raton[i][p.Source], new-old)
			}
		}
		if i, j, ok := foodItem(plain); ok {
			food[i][j][p.Source] = append(food[i][j][p.Source], new-old)
		}
	}

	return Month{Month: month.Format("2006-01"), Raton: ratonIndex(raton), Food: foodIndex(food)}
}

// foodItem finds the first item a product can be.
func foodItem(plain string) (int, int, bool) {
	for i, g := range basket.Food {
		for j, item := range g.Items {
			if item.matches(plain) {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// drawn picks as many values as there are, with some of them repeated. Without a random source, they
// are the ones there are.
func drawn[T any](values []T, random *rand.Rand) []T {
	if random == nil {
		return values
	}
	picked := make([]T, len(values))
	for i := range picked {
		picked[i] = values[random.IntN(len(values))]
	}
	return picked
}

// measure works out the change and its margin: the one that 8 out of 10 draws stay in.
func (index *Index) measure(change func(random *rand.Rand) float64) {
	index.Change = change(nil)
	random := rand.New(rand.NewPCG(2026, 10))
	rounds := make([]float64, marginRounds)
	for i := range rounds {
		rounds[i] = change(random)
	}
	sort.Float64s(rounds)
	index.Low, index.High = rounds[marginRounds/10], rounds[marginRounds*9/10]
}

// finish turns the weights into percents and puts first what moved the index the most.
func (index *Index) finish() {
	total := 0.0
	for _, part := range index.Parts {
		total += part.Weight
	}
	for i := range index.Parts {
		index.Parts[i].Weight *= 100 / total
	}
	sort.SliceStable(index.Parts, func(i, j int) bool {
		a, b := index.Parts[i], index.Parts[j]
		return math.Abs(a.Change*a.Weight) > math.Abs(b.Change*b.Weight)
	})
}

// ratonIndex weighs each product by how much it is searched. Every owner counts the same in it.
func ratonIndex(all []changes) (index Index) {
	type part struct{ change, weight float64 }
	var parts []part
	for i, c := range all {
		var owners []float64
		for _, stores := range c.byOwner() {
			owners = append(owners, mean(slices.Concat(stores...)))
		}
		if len(owners) == 0 {
			continue
		}
		p := part{mean(owners), basket.Raton[i].Weight}
		parts = append(parts, p)
		index.Parts = append(index.Parts, Part{basket.Raton[i].Name, percent(p.change), p.weight})
		index.Products += c.count()
	}
	if len(parts) == 0 {
		return Index{}
	}

	index.measure(func(random *rand.Rand) float64 {
		sum, weights := 0.0, 0.0
		for _, p := range drawn(parts, random) {
			sum += p.change * p.weight
			weights += p.weight
		}
		return percent(sum / weights)
	})
	index.finish()
	return index
}

// pricedItem has the changes of an item by owner and store.
type pricedItem struct {
	owners [][][]float64
	share  float64
}

func (it pricedItem) change(random *rand.Rand) float64 {
	owners := make([]float64, len(it.owners))
	for i, stores := range it.owners {
		byStore := make([]float64, len(stores))
		for j, values := range stores {
			byStore[j] = mean(drawn(values, random))
		}
		owners[i] = mean(byStore)
	}
	return mean(owners)
}

type pricedGroup struct {
	name   string
	weight float64
	items  []pricedItem
}

// foodIndex goes the way INDEC does: products, then items, then groups, each with its weight.
func foodIndex(all [][]changes) (index Index) {
	var groups []pricedGroup
	for i, items := range all {
		g := pricedGroup{name: basket.Food[i].Name, weight: basket.Food[i].Weight}
		for j, c := range items {
			owners := c.byOwner()
			// One owner, or a couple of products, say little about the whole item.
			if len(owners) < 2 || c.count() < 3 {
				continue
			}
			g.items = append(g.items, pricedItem{owners, basket.Food[i].Items[j].Share})
			index.Products += c.count()
		}
		if len(g.items) > 0 {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		return Index{}
	}

	change := func(g pricedGroup, random *rand.Rand) float64 {
		var fixed, fixedShare float64
		var rest []pricedItem
		for _, it := range g.items {
			if it.share > 0 && len(g.items) > 1 {
				fixed += it.share * it.change(random)
				fixedShare += it.share
				continue
			}
			rest = append(rest, it)
		}
		var values []float64
		for _, it := range drawn(rest, random) {
			values = append(values, it.change(random))
		}
		return fixed + (1-fixedShare)*mean(values)
	}
	for _, g := range groups {
		index.Parts = append(index.Parts, Part{g.name, percent(change(g, nil)), g.weight})
	}

	index.measure(func(random *rand.Rand) float64 {
		sum, weights := 0.0, 0.0
		for _, g := range groups {
			sum += g.weight * percent(change(g, random))
			weights += g.weight
		}
		return sum / weights
	})
	index.finish()
	return index
}
