package history

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"
)

func TestIndexDataWritesEveryProductOnce(t *testing.T) {
	ts := storeWithMilk(t)
	record(t, ts, Item{Source: "disco", ID: "2", Name: "Seen once", Price: 10})

	var data bytes.Buffer
	products, err := IndexData(ts.path, &data)
	if err != nil || products != 3 {
		t.Fatalf("expected the 3 milks of Argentina, got %d (%v)", products, err)
	}
	zip, err := gzip.NewReader(&data)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(zip)
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	if len(lines) != 4 || lines[0] != "2026-10-09" {
		t.Fatalf("unexpected lines:\n%s", text)
	}
	if want := "carrefour\t1\tLT\t1\tLeche entera 1 L\t0=1000 1 2 "; !strings.HasPrefix(lines[1], want) {
		t.Errorf("expected %q, got %q", want, lines[1])
	}
	if !strings.Contains(lines[1], " 22 23=1100 24 ") {
		t.Errorf("expected the price of November on day 23: %q", lines[1])
	}
	if strings.Contains(string(text), "co-jumbo") || strings.Contains(string(text), "Seen once") {
		t.Error("other countries and products seen a few days must be left out")
	}
}
