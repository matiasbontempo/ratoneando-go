package inflation

import (
	"sort"
)

// Sources are the chains of the index. A pharmacy and a marketplace are not comparable shelves.
var Sources = []string{"carrefour", "diaonline", "disco", "jumbo", "masonline", "vea"}

// Candidate is a store product that could stand for an item.
type Candidate struct {
	Product
	Months int // months with enough data to have a price
	Days   int // days with a known price
}

// Candidates lists, for every item and chain, the products that match, best covered first.
func Candidates(products []Product, readings []Reading, options Options) map[string]map[string][]Candidate {
	byProduct := map[key][]Reading{}
	for _, r := range readings {
		k := key{r.Source, r.ID}
		byProduct[k] = append(byProduct[k], r)
	}

	result := map[string]map[string][]Candidate{}
	for _, item := range Items {
		result[item.ID] = map[string][]Candidate{}
		for _, p := range products {
			if !item.Matches(p) {
				continue
			}
			days := dailyPrices(byProduct[key{p.Source, p.ID}], options)
			months := monthlyPrices(Entry{}, days, p.UnitFactor, options.MinDays)
			result[item.ID][p.Source] = append(result[item.ID][p.Source], Candidate{p, len(months), len(days)})
		}
		for _, candidates := range result[item.ID] {
			sort.Slice(candidates, func(i, j int) bool {
				a, b := candidates[i], candidates[j]
				if a.Months != b.Months {
					return a.Months > b.Months
				}
				if a.Days != b.Days {
					return a.Days > b.Days
				}
				return a.ID < b.ID
			})
		}
	}
	return result
}

// Propose freezes one product per item and chain: the best covered one. Items that fewer than
// MinStores chains carry are left out. The result is a draft to review by hand.
func Propose(candidates map[string]map[string][]Candidate, options Options) []Entry {
	var entries []Entry
	for _, item := range Items {
		var chosen []Entry
		for _, source := range Sources {
			if list := candidates[item.ID][source]; len(list) > 0 && list[0].Months > 0 {
				chosen = append(chosen, Entry{Item: item.ID, Source: source, ID: list[0].ID, Name: list[0].Name})
			}
		}
		if len(chosen) >= options.MinStores {
			entries = append(entries, chosen...)
		}
	}
	return entries
}
