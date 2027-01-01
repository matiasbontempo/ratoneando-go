package history

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"ratoneando/inflation"
	"ratoneando/utils/logger"
)

const (
	// Products seen on fewer days than this cannot have a monthly price, so they are left out.
	indexDataMinDays   = 10
	indexDataChunkSize = 3000
)

var argentina = time.FixedZone("ART", -3*60*60)

// IndexData writes the readings of the index's chains as compressed text, one product per line:
// source, id, unit, unit factor, name and its prices. A price is "day=price" the first time and when
// it changes, and only "day" when it was seen again without a change. Days count from the first day.
func IndexData(dbPath string, w io.Writer) (products int, err error) {
	export, err := OpenExport(dbPath)
	if err != nil {
		return 0, err
	}
	defer export.Close()

	first := inflation.DefaultOptions(time.Now()).From
	marks := strings.TrimSuffix(strings.Repeat("?,", len(inflation.Sources)), ",")
	args := make([]any, 0, len(inflation.Sources)+1)
	for _, source := range inflation.Sources {
		args = append(args, source)
	}
	args = append(args, first.Unix())

	rows, err := export.db.Query(`SELECT o.source, o.id, COALESCE(s.unit, ''), COALESCE(s.unit_factor, 0), s.name, o.ts, o.price
		FROM observation o JOIN sku s ON s.source = o.source AND s.id = o.id
		WHERE o.source IN (`+marks+`) AND o.ts >= ? ORDER BY o.source, o.id, o.ts`, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	zip, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(zip, "%s\n", first.Format("2006-01-02"))

	// The last price of each day is the one that counts.
	type dayPrice struct {
		day   int
		price float64
	}
	var current, header string
	var days []dayPrice
	flush := func() error {
		if len(days) < indexDataMinDays {
			return nil
		}
		products++
		var line strings.Builder
		line.WriteString(header)
		previous := 0.0
		for i, d := range days {
			if i > 0 {
				line.WriteByte(' ')
			}
			line.WriteString(strconv.Itoa(d.day))
			if d.price != previous {
				line.WriteString("=" + strconv.FormatFloat(d.price, 'f', -1, 64))
				previous = d.price
			}
		}
		line.WriteByte('\n')
		_, err := io.WriteString(zip, line.String())
		return err
	}

	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	for rows.Next() {
		var source, id, unit, name string
		var factor, price float64
		var ts int64
		if err := rows.Scan(&source, &id, &unit, &factor, &name, &ts, &price); err != nil {
			return products, err
		}
		if key := source + "|" + id; key != current {
			if err := flush(); err != nil {
				return products, err
			}
			current, days = key, days[:0]
			header = strings.Join([]string{source, clean.Replace(id), unit, strconv.FormatFloat(factor, 'f', -1, 64), clean.Replace(name)}, "\t") + "\t"
		}
		day := int(time.Unix(ts, 0).In(argentina).Sub(first).Hours() / 24)
		if n := len(days); n > 0 && days[n-1].day == day {
			days[n-1].price = price
		} else {
			days = append(days, dayPrice{day, price})
		}
	}
	if err := rows.Err(); err != nil {
		return products, err
	}
	if err := flush(); err != nil {
		return products, err
	}
	return products, zip.Close()
}

// LogIndexData writes IndexData to the service's private logs, in numbered lines.
func LogIndexData(dbPath string) {
	defer func() {
		if r := recover(); r != nil {
			logger.LogError(fmt.Sprintf("IDXDATA failed: %v", r))
		}
	}()
	time.Sleep(indexReportDelay)

	var data bytes.Buffer
	products, err := IndexData(dbPath, &data)
	if err != nil {
		logger.LogError("IDXDATA failed: " + err.Error())
		return
	}

	text := base64.StdEncoding.EncodeToString(data.Bytes())
	lines := (len(text) + indexDataChunkSize - 1) / indexDataChunkSize
	logger.Log(fmt.Sprintf("IDXDATA start %d products, %d lines, sha256 %x", products, lines, sha256.Sum256(data.Bytes())))
	for i := 0; i < lines; i++ {
		end := min((i+1)*indexDataChunkSize, len(text))
		logger.Log(fmt.Sprintf("IDXDATA %05d %s", i+1, text[i*indexDataChunkSize:end]))
		time.Sleep(indexReportLinePause)
	}
	logger.Log("IDXDATA end")
}
