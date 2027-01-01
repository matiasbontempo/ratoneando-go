package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"ratoneando/inflation"
	"ratoneando/products"
	"ratoneando/unit"
	"ratoneando/utils/logger"
)

const (
	inflationDelay    = 30 * time.Second
	inflationInterval = 6 * time.Hour
	// A month is shown from the second day of the next one: there is a day to look at it first.
	inflationWait = 24 * time.Hour
)

var argentina = time.FixedZone("ART", -3*60*60)

var lastInflation atomic.Pointer[inflation.Month]

// Inflation returns the last finished month, or nil when there is none to show: it has not been
// worked out yet, its first day to be seen has not come, or something in it looks wrong.
func Inflation(now time.Time) *inflation.Month {
	month := lastInflation.Load()
	if month == nil || month.Month != closedMonth(now.Add(-inflationWait)).Format("2006-01") || len(month.Problems()) > 0 {
		return nil
	}
	return month
}

// closedMonth is the first day of the last month that is over.
func closedMonth(now time.Time) time.Time {
	now = now.In(argentina)
	return time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, argentina)
}

// loadPrices reads the prices of the index's stores from one moment until another, one per product
// and day: the last of each day.
func loadPrices(ctx context.Context, dbPath string, from, until time.Time) ([]inflation.Product, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var sources []any
	for source := range inflation.Sources {
		sources = append(sources, source)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(sources)), ",")
	rows, err := db.QueryContext(ctx, `SELECT o.source, o.id, COALESCE(s.unit, ''), COALESCE(s.unit_factor, 0), s.name, o.ts, o.price
		FROM observation o JOIN sku s ON s.source = o.source AND s.id = o.id
		WHERE o.source IN (`+marks+`) AND o.ts >= ? AND o.ts < ? AND o.price > 0
		ORDER BY o.source, o.id, o.ts`, append(sources, from.Unix(), until.Unix())...)
	if err != nil {
		return nil, fmt.Errorf("reading prices: %w", err)
	}
	defer rows.Close()

	var all []inflation.Product
	for rows.Next() {
		var p inflation.Product
		var ts int64
		var price float64
		if err := rows.Scan(&p.Source, &p.ID, &p.Unit, &p.Size, &p.Name, &ts, &price); err != nil {
			return nil, err
		}
		if n := len(all); n == 0 || all[n-1].Source != p.Source || all[n-1].ID != p.ID {
			// What the store sells by weight is right as it was recorded. For the rest, the name is
			// read again, because it is better understood now than when some were recorded.
			if u, size := unit.ExtractUnit(products.ExtendedSchema{Name: p.Name}); (u == "KG" || u == "LT" || u == "MT") && !(p.Unit == "KG" && p.Size == 1) {
				p.Unit, p.Size = u, size
			}
			all = append(all, p)
		}
		prices := &all[len(all)-1].Prices
		day := inflation.DayOf(time.Unix(ts, 0))
		if n := len(*prices); n > 0 && (*prices)[n-1].Day == day {
			(*prices)[n-1].Price = price
		} else {
			*prices = append(*prices, inflation.DayPrice{Day: day, Price: price})
		}
	}
	return all, rows.Err()
}

// workOutInflation works out the last finished month, unless it already has it.
func workOutInflation(ctx context.Context, dbPath string, now time.Time) error {
	month := closedMonth(now)
	if last := lastInflation.Load(); last != nil && last.Month == month.Format("2006-01") {
		return nil
	}

	started := time.Now()
	prices, err := loadPrices(ctx, dbPath, inflation.FirstDayNeeded(month), month.AddDate(0, 1, 0))
	if err != nil {
		return err
	}
	result := inflation.Compute(prices, month)
	lastInflation.Store(&result)

	// For whoever looks at it before it is shown.
	line, err := json.Marshal(result)
	if err != nil {
		return err
	}
	logger.Log(fmt.Sprintf("INFLATION %s worked out in %s", line, time.Since(started).Round(time.Millisecond)))
	if problems := result.Problems(); len(problems) > 0 {
		logger.LogWarn("INFLATION " + result.Month + " will not be shown: " + strings.Join(problems, "; "))
	}
	return nil
}

// runInflation keeps the last finished month at hand, away from the requests. Whatever goes wrong is
// logged, and the API keeps serving.
func (r *Recorder) runInflation(dbPath string) {
	defer r.working.Done()
	defer func() {
		if problem := recover(); problem != nil {
			logger.LogError(fmt.Sprintf("Inflation failed: %v", problem))
		}
	}()

	timer := time.NewTimer(inflationDelay)
	defer timer.Stop()
	for {
		select {
		case <-r.backups.Done():
			return
		case <-timer.C:
			if err := workOutInflation(r.backups, dbPath, time.Now()); err != nil && r.backups.Err() == nil {
				logger.LogError("Inflation failed: " + err.Error())
			}
			timer.Reset(inflationInterval)
		}
	}
}
