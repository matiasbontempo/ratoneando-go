package history

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	"ratoneando/inflation"
)

// Export reads a history database without ever writing to it, for the offline index. It is meant
// for a downloaded backup.
type Export struct {
	db *sql.DB
}

// OpenExport opens an existing database for reading only.
func OpenExport(path string) (*Export, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	return &Export{db: db}, nil
}

func (e *Export) Close() error { return e.db.Close() }

// Products returns every recorded product.
func (e *Export) Products() ([]inflation.Product, error) {
	rows, err := e.db.Query(`SELECT source, id, name, COALESCE(unit, ''), COALESCE(unit_factor, 0) FROM sku`)
	if err != nil {
		return nil, fmt.Errorf("reading products: %w", err)
	}
	defer rows.Close()

	var products []inflation.Product
	for rows.Next() {
		var p inflation.Product
		if err := rows.Scan(&p.Source, &p.ID, &p.Name, &p.Unit, &p.UnitFactor); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// Readings returns the recorded prices of the given products, oldest first.
func (e *Export) Readings(products []inflation.Product) ([]inflation.Reading, error) {
	statement, err := e.db.Prepare(`SELECT ts, price FROM observation WHERE source = ? AND id = ? ORDER BY ts`)
	if err != nil {
		return nil, fmt.Errorf("reading prices: %w", err)
	}
	defer statement.Close()

	var readings []inflation.Reading
	for _, p := range products {
		rows, err := statement.Query(p.Source, p.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			reading := inflation.Reading{Source: p.Source, ID: p.ID}
			if err := rows.Scan(&reading.TS, &reading.Price); err != nil {
				rows.Close()
				return nil, err
			}
			readings = append(readings, reading)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return readings, nil
}

// SourceStats says how much history a store has.
type SourceStats struct {
	Source   string
	Products int
	Readings int
	First    time.Time
	Last     time.Time
}

// Stats summarizes the database, one line per store.
func (e *Export) Stats() ([]SourceStats, error) {
	rows, err := e.db.Query(
		`SELECT source, COUNT(DISTINCT id), COUNT(*), MIN(ts), MAX(ts) FROM observation GROUP BY source ORDER BY source`)
	if err != nil {
		return nil, fmt.Errorf("reading stats: %w", err)
	}
	defer rows.Close()

	var stats []SourceStats
	for rows.Next() {
		var s SourceStats
		var first, last int64
		if err := rows.Scan(&s.Source, &s.Products, &s.Readings, &first, &last); err != nil {
			return nil, err
		}
		s.First, s.Last = time.Unix(first, 0), time.Unix(last, 0)
		stats = append(stats, s)
	}
	return stats, rows.Err()
}
