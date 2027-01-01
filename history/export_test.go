package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"ratoneando/inflation"
)

func TestExportReadsABackupWithoutWriting(t *testing.T) {
	ts := newTestStore(t)
	record(t, ts, item(1000))
	ts.advance(25 * time.Hour)
	record(t, ts, item(1100))
	if err := ts.Backup(context.Background()); err != nil {
		t.Fatal(err)
	}

	export, err := OpenExport(ts.path + ".backup")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { export.Close() })

	products, err := export.Products()
	if err != nil || len(products) != 1 {
		t.Fatalf("unexpected products %+v (%v)", products, err)
	}
	if want := (inflation.Product{Source: "disco", ID: "1", Name: "Leche 1 L", Unit: "LT", UnitFactor: 1}); products[0] != want {
		t.Fatalf("expected %+v, got %+v", want, products[0])
	}

	readings, err := export.Readings(products)
	if err != nil || len(readings) != 2 || readings[0].Price != 1000 || readings[1].Price != 1100 {
		t.Fatalf("unexpected readings %+v (%v)", readings, err)
	}

	stats, err := export.Stats()
	if err != nil || len(stats) != 1 || stats[0].Products != 1 || stats[0].Readings != 2 {
		t.Fatalf("unexpected stats %+v (%v)", stats, err)
	}

	if _, err := export.db.Exec(`DELETE FROM sku`); err == nil {
		t.Fatal("an export must not be able to write")
	}
}

func TestExportNeedsAnExistingFile(t *testing.T) {
	if _, err := OpenExport(filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Fatal("expected an error instead of an empty new database")
	}
}
