package history

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ratoneando/inflation"
	"ratoneando/utils/logger"
)

const (
	// The report waits for the service to be up, and is written slowly: Railway drops the lines
	// of a service that logs too many per second.
	indexReportDelay     = 30 * time.Second
	indexReportLinePause = 10 * time.Millisecond
)

// IndexReport works out the Ratoneando index from the history database, without writing to it.
// With an empty basket (JSON) it proposes one and uses it, so a single run is enough to review both.
func IndexReport(dbPath, basket string) (string, error) {
	export, err := OpenExport(dbPath)
	if err != nil {
		return "", err
	}
	defer export.Close()

	stats, err := export.Stats()
	if err != nil {
		return "", err
	}
	var last time.Time
	for _, s := range stats {
		if s.Last.After(last) {
			last = s.Last
		}
	}
	if last.IsZero() {
		return "", fmt.Errorf("the history is empty")
	}
	end, err := inflation.EndOfDay("", last)
	if err != nil {
		return "", err
	}
	options := inflation.DefaultOptions(end)

	all, err := export.Products()
	if err != nil {
		return "", err
	}

	var out strings.Builder
	for _, s := range stats {
		fmt.Fprintf(&out, "%-12s %6d productos %8d lecturas, del %s al %s\n", s.Source, s.Products, s.Readings,
			s.First.Format("2006-01-02"), s.Last.Format("2006-01-02"))
	}

	var entries []inflation.Entry
	var products []inflation.Product
	if basket != "" {
		if err := json.Unmarshal([]byte(basket), &entries); err != nil {
			return "", fmt.Errorf("reading the basket: %w", err)
		}
		wanted := map[string]bool{}
		for _, entry := range entries {
			wanted[entry.Source+"|"+entry.ID] = true
		}
		for _, p := range all {
			if wanted[p.Source+"|"+p.ID] {
				products = append(products, p)
			}
		}
	} else {
		products = inflation.Relevant(all)
	}

	readings, err := export.Readings(products)
	if err != nil {
		return "", err
	}
	if basket == "" {
		candidates := inflation.Candidates(products, readings, options)
		entries = inflation.Propose(candidates, options)
		out.WriteString("\n" + inflation.CandidatesText(candidates, options))
	}

	total, err := inflation.Compute(entries, products, readings, options)
	if err != nil {
		return "", err
	}
	food, err := inflation.Compute(inflation.OnlyFood(entries), products, readings, options)
	if err != nil {
		return "", err
	}

	out.WriteString("\nPrecio por unidad de cada producto, por mes\n")
	out.WriteString(inflation.PricesText(entries, products, readings, options))
	out.WriteString("\n" + inflation.ReportText("Canasta completa", total, true))
	out.WriteString("\n" + inflation.ReportText("Solo alimentos y bebidas (para comparar con INDEC)", food, false))
	return out.String(), nil
}

// LogIndexReport writes the report to the service's private logs. It is meant to run in the
// background: whatever goes wrong is logged and the API keeps serving.
func LogIndexReport(dbPath, basket string) {
	defer func() {
		if r := recover(); r != nil {
			logger.LogError(fmt.Sprintf("INDEX failed: %v", r))
		}
	}()
	time.Sleep(indexReportDelay)

	started := time.Now()
	report, err := IndexReport(dbPath, basket)
	if err != nil {
		logger.LogError("INDEX failed: " + err.Error())
		return
	}

	took := time.Since(started).Round(time.Millisecond)
	lines := strings.Split(strings.TrimSpace(report), "\n")
	logger.Log(fmt.Sprintf("INDEX 0000 start, %d lines, worked out in %s", len(lines), took))
	for i, line := range lines {
		logger.Log(fmt.Sprintf("INDEX %04d %s", i+1, line))
		time.Sleep(indexReportLinePause)
	}
	logger.Log(fmt.Sprintf("INDEX %04d end", len(lines)+1))
}
