package inflation

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// EndOfDay is the moment the data ends: the end of the given day, or the last reading.
func EndOfDay(day string, last time.Time) (time.Time, error) {
	if day == "" {
		return last.Add(time.Second), nil
	}
	date, err := time.ParseInLocation(dateLayout, day, argentina)
	if err != nil {
		return time.Time{}, fmt.Errorf("the day must be YYYY-MM-DD: %w", err)
	}
	return date.AddDate(0, 0, 1), nil
}

// Relevant keeps the products of the index's chains that match some item.
func Relevant(products []Product) []Product {
	chains := map[string]bool{}
	for _, source := range Sources {
		chains[source] = true
	}

	var relevant []Product
	for _, p := range products {
		if !chains[p.Source] {
			continue
		}
		for _, item := range Items {
			if item.Matches(p) {
				relevant = append(relevant, p)
				break
			}
		}
	}
	return relevant
}

// CandidatesText shows up to three options per item and chain, the proposed one first.
func CandidatesText(candidates map[string]map[string][]Candidate, options Options) string {
	const shown = 3
	var out strings.Builder
	for _, item := range Items {
		usable := 0
		for _, source := range Sources {
			if list := candidates[item.ID][source]; len(list) > 0 && list[0].Months > 0 {
				usable++
			}
		}
		note := ""
		if usable < options.MinStores {
			note = "  << queda afuera"
		}
		fmt.Fprintf(&out, "%s (%d de %d cadenas)%s\n", item.Name, usable, len(Sources), note)
		for _, source := range Sources {
			for i, c := range candidates[item.ID][source] {
				if i == shown {
					break
				}
				mark := " "
				if i == 0 && c.Months > 0 {
					mark = "*"
				}
				fmt.Fprintf(&out, "  %s %-10s %-12s %3d días, %d meses  %s\n", mark, source, c.ID, c.Days, c.Months, c.Name)
			}
		}
	}
	return out.String()
}

// ReportText is the report to review by hand. With audit it lists every item and everything dropped.
func ReportText(title string, report Report, audit bool) string {
	var out strings.Builder
	fmt.Fprintf(&out, "== %s ==\n", title)
	if len(report.Months) == 0 {
		out.WriteString("No hay ningún mes con datos suficientes.\n")
		return out.String()
	}

	fmt.Fprintf(&out, "%-8s %9s %8s %9s %8s %8s %8s\n", "mes", "promedio", "var %", "ratón", "var %", "ahorro %", "items")
	for _, m := range report.Months {
		status := "publicable"
		if !m.Publishable {
			status = "no publicar: " + strings.Join(m.WhyNot, "; ")
		}
		fmt.Fprintf(&out, "%-8s %9.2f %+8.1f %9.2f %+8.1f %8.1f %4d/%-3d %s\n",
			m.Month, m.Average, m.AverageChange, m.Raton, m.RatonChange, m.Saving, m.Items, m.BasketItems, status)
	}
	if !audit {
		return out.String()
	}

	out.WriteString("\nCambio por producto\n")
	for _, c := range report.Changes {
		fmt.Fprintf(&out, "%s %-20s %+6.1f%%  ratón %+6.1f%%  %s\n",
			c.Month, c.Item, (c.Average-1)*100, (c.Raton-1)*100, strings.Join(c.Stores, ", "))
	}
	out.WriteString("\nLo que quedó afuera\n")
	for _, d := range report.Dropped {
		fmt.Fprintf(&out, "%s %-20s %-10s %s\n", d.Month, d.Item, d.Source, d.Reason)
	}
	return out.String()
}

// PricesText shows the monthly unit price of every product of the basket, to check it by hand.
func PricesText(entries []Entry, products []Product, readings []Reading, options Options) string {
	factors := map[key]Product{}
	for _, p := range products {
		factors[key{p.Source, p.ID}] = p
	}
	byProduct := map[key][]Reading{}
	for _, r := range readings {
		k := key{r.Source, r.ID}
		byProduct[k] = append(byProduct[k], r)
	}

	var out strings.Builder
	for _, entry := range entries {
		k := key{entry.Source, entry.ID}
		months := monthlyPrices(entry, dailyPrices(byProduct[k], options), factors[k].UnitFactor, options.MinDays)
		names := make([]string, 0, len(months))
		for month := range months {
			names = append(names, month)
		}
		sort.Strings(names)

		prices := make([]string, 0, len(names))
		for _, month := range names {
			prices = append(prices, fmt.Sprintf("%s %.2f", month, months[month]))
		}
		fmt.Fprintf(&out, "%-20s %-10s %-10s %s  [%s]\n", entry.Item, entry.Source, entry.ID,
			strings.Join(prices, "  "), factors[k].Name)
	}
	return out.String()
}
