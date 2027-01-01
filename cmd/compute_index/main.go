// compute_index works out the Ratoneando index from a downloaded copy of the history database. It
// never writes to the database and publishes nothing: it prints a report to review by hand.
//
//	go run ./cmd/compute_index -db history-backup.db -propose basket.json
//	go run ./cmd/compute_index -db history-backup.db -basket basket.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"ratoneando/history"
	"ratoneando/inflation"
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}

func main() {
	dbPath := flag.String("db", "", "history database to read")
	proposePath := flag.String("propose", "", "write a proposed basket here, to review by hand")
	basketPath := flag.String("basket", "", "basket to use (JSON)")
	until := flag.String("until", "", "last day to use, YYYY-MM-DD (default: the last reading)")
	asJSON := flag.Bool("json", false, "print the full report as JSON")
	flag.Parse()

	if *dbPath == "" || (*proposePath == "") == (*basketPath == "") {
		fmt.Fprintln(os.Stderr, "Usage: compute_index -db FILE (-propose FILE | -basket FILE) [-until YYYY-MM-DD] [-json]")
		os.Exit(2)
	}

	export, err := history.OpenExport(*dbPath)
	if err != nil {
		fail(err)
	}
	defer export.Close()

	stats, err := export.Stats()
	if err != nil {
		fail(err)
	}
	var last time.Time
	for _, s := range stats {
		if s.Last.After(last) {
			last = s.Last
		}
	}
	end, err := inflation.EndOfDay(*until, last)
	if err != nil {
		fail(err)
	}
	options := inflation.DefaultOptions(end)

	products, err := export.Products()
	if err != nil {
		fail(err)
	}

	if *proposePath != "" {
		readings, err := export.Readings(inflation.Relevant(products))
		if err != nil {
			fail(err)
		}
		for _, s := range stats {
			fmt.Printf("%-12s %6d productos %8d lecturas, del %s al %s\n", s.Source, s.Products, s.Readings,
				s.First.Format("2006-01-02"), s.Last.Format("2006-01-02"))
		}
		candidates := inflation.Candidates(products, readings, options)
		entries := inflation.Propose(candidates, options)
		fmt.Print("\n" + inflation.CandidatesText(candidates, options))

		file, err := json.MarshalIndent(entries, "", "  ")
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*proposePath, append(file, '\n'), 0o644); err != nil {
			fail(err)
		}
		return
	}

	file, err := os.ReadFile(*basketPath)
	if err != nil {
		fail(err)
	}
	var entries []inflation.Entry
	if err := json.Unmarshal(file, &entries); err != nil {
		fail(err)
	}

	var frozen []inflation.Product
	for _, p := range products {
		for _, entry := range entries {
			if entry.Source == p.Source && entry.ID == p.ID {
				frozen = append(frozen, p)
				break
			}
		}
	}
	readings, err := export.Readings(frozen)
	if err != nil {
		fail(err)
	}

	total, err := inflation.Compute(entries, frozen, readings, options)
	if err != nil {
		fail(err)
	}
	food, err := inflation.Compute(inflation.OnlyFood(entries), frozen, readings, options)
	if err != nil {
		fail(err)
	}

	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(map[string]inflation.Report{"total": total, "food": food}); err != nil {
			fail(err)
		}
		return
	}
	fmt.Print(inflation.ReportText("Canasta completa", total, true))
	fmt.Print("\n" + inflation.ReportText("Solo alimentos y bebidas (para comparar con INDEC)", food, false))
}
