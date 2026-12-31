package history

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"ratoneando/products"
)

func shown(id int) []products.Schema {
	return []products.Schema{{Source: "disco", ID: fmt.Sprint(id), Name: "Leche 1 L", Price: 1000}}
}

func useTestRecorder(t *testing.T) *testStore {
	t.Helper()
	ts := newTestStore(t)
	start(ts.Store)
	t.Cleanup(func() { recorder = nil })
	return ts
}

// readBack opens the file again, because Close leaves the original store unusable.
func readBack(t *testing.T, path string) int {
	t.Helper()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	return (&testStore{Store: store}).observations(t)
}

func TestCloseWritesTheQueuedReadings(t *testing.T) {
	ts := useTestRecorder(t)

	ts.mu.Lock() // the writer can't advance, so the readings stay in the queue
	for i := 0; i < 50; i++ {
		Record(shown(i))
	}
	if len(recorder.queue) < 49 {
		t.Fatalf("expected the readings to be waiting, got %d", len(recorder.queue))
	}
	time.AfterFunc(50*time.Millisecond, ts.mu.Unlock)

	if err := Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, ts.path); got != 50 {
		t.Fatalf("expected 50 readings, got %d", got)
	}
}

func TestCloseGivesUpWhenTheContextEnds(t *testing.T) {
	ts := useTestRecorder(t)
	r := recorder

	ts.mu.Lock()
	Record(shown(1))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := Close(ctx)
	ts.mu.Unlock()
	r.working.Wait()

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a deadline error, got %v", err)
	}
}

func TestRecordAfterCloseDoesNotPanic(t *testing.T) {
	useTestRecorder(t)

	for i := 0; i < 2; i++ {
		if err := Close(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	Record(shown(1))
	Annotate(shown(1))
}

func TestCloseWithoutHistory(t *testing.T) {
	recorder = nil
	if err := Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCloseStopsTheBackups(t *testing.T) {
	useTestRecorder(t)
	recorder.working.Add(1)
	go recorder.runBackups() // waits for a minute before the first copy

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCancelledBackupKeepsThePreviousCopy(t *testing.T) {
	ts := newTestStore(t)
	if _, err := ts.Record([]Item{item(100)}); err != nil {
		t.Fatal(err)
	}
	if err := ts.Backup(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Enough rows for the copy to take longer than the deadline.
	if _, err := ts.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100000)
		INSERT INTO observation (source, id, ts, price) SELECT 'disco', '2', i, i FROM n`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	started := time.Now()
	if err := ts.Backup(ctx); err == nil {
		t.Skip("the copy finished before the deadline")
	}
	t.Logf("stopped after %s", time.Since(started))

	if _, err := os.Stat(ts.path + ".backup.tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected no temporary file, got %v", err)
	}
	if got := readBack(t, ts.path+".backup"); got != 1 {
		t.Fatalf("expected the previous copy with 1 reading, got %d", got)
	}
}
