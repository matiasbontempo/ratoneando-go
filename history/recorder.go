package history

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ratoneando/config"
	"ratoneando/products"
	"ratoneando/utils/logger"
)

const (
	backupInterval     = 24 * time.Hour
	startupBackupDelay = time.Minute
)

var recorder *Recorder

// Recorder takes readings off the request path and writes them from a single goroutine.
type Recorder struct {
	store *Store
	queue chan []Item

	mu     sync.RWMutex // guards closed, so nothing is sent on a closed queue
	closed bool

	working sync.WaitGroup // the writer, the backups and the inflation
	backups context.Context
	stop    context.CancelFunc
}

// Init starts recording if HISTORY_ENABLED is set. If anything fails, the API keeps working
// without history.
func Init() {
	if !config.HISTORY_ENABLED {
		logger.Log("Price history is disabled")
		return
	}

	store, err := Open(config.HISTORY_DB_PATH)
	if err != nil {
		logger.LogError("Price history disabled, could not open the database: " + err.Error())
		return
	}

	purgeConfiguredSources(store)

	start(store)
	recorder.working.Add(2)
	go recorder.runBackups()
	go recorder.runInflation(config.HISTORY_DB_PATH)

	logger.Log("Price history enabled: " + config.HISTORY_DB_PATH)
}

// purgeConfiguredSources runs the one-off cleanup asked for with HISTORY_PURGE_SOURCES, limited to
// the readings taken before HISTORY_PURGE_BEFORE. Without a date nothing is deleted.
func purgeConfiguredSources(store *Store) {
	var sources []string
	for _, source := range strings.Split(config.HISTORY_PURGE_SOURCES, ",") {
		if source = strings.TrimSpace(source); source != "" {
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		return
	}

	before, err := time.Parse("2006-01-02", config.HISTORY_PURGE_BEFORE)
	if err != nil {
		logger.LogWarn("Price history not purged: HISTORY_PURGE_SOURCES also needs HISTORY_PURGE_BEFORE (YYYY-MM-DD)")
		return
	}

	observations, skus, err := store.PurgeSources(sources, before)
	if err != nil {
		logger.LogError("Price history purge failed: " + err.Error())
		return
	}
	logger.Log(fmt.Sprintf(
		"Price history before %s purged for %s: %d products, %d readings. Unset HISTORY_PURGE_SOURCES.",
		config.HISTORY_PURGE_BEFORE, strings.Join(sources, ", "), skus, observations,
	))
}

// start installs the store and starts the writer goroutine. Tests use it with a temporary store.
func start(store *Store) {
	backups, stop := context.WithCancel(context.Background())
	recorder = &Recorder{store: store, queue: make(chan []Item, 64), backups: backups, stop: stop}
	recorder.working.Add(1)
	go recorder.run()
}

// Close stops taking readings, writes the ones already queued and closes the database. A backup in
// progress is abandoned: the previous copy stays in place and the next start makes a new one. If ctx
// ends first the database is left open, which SQLite recovers from on the next start.
func Close(ctx context.Context) error {
	r := recorder
	if r == nil {
		return nil
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	close(r.queue)
	r.mu.Unlock()
	r.stop()

	done := make(chan struct{})
	go func() {
		r.working.Wait()
		close(done)
	}()

	select {
	case <-done:
		return r.store.Close()
	case <-ctx.Done():
		return fmt.Errorf("%d batches left to write: %w", len(r.queue), ctx.Err())
	}
}

// UseStore enables history on an already opened store, without a database path or backups.
// It exists for tests of the packages that read history.
func UseStore(store *Store) {
	start(store)
}

// Active returns the store when history is enabled, or nil.
func Active() *Store {
	if recorder == nil {
		return nil
	}
	return recorder.store
}

// Annotate adds a history summary to the products that have enough data. It never fails a
// search: on any error the products are left as they are.
func Annotate(shown []products.Schema) {
	store := Active()
	if store == nil || len(shown) == 0 {
		return
	}

	keys := make([]Key, len(shown))
	for i, product := range shown {
		keys[i] = Key{Source: product.Source, ID: product.ID, Price: product.Price}
	}

	summaries, err := store.Summaries(keys)
	if err != nil {
		logger.LogError("Price history read failed: " + err.Error())
		return
	}
	for i, key := range keys {
		if summary, ok := summaries[key]; ok {
			s := summary
			shown[i].History = &s
		}
	}
}

func (r *Recorder) run() {
	defer r.working.Done()
	for items := range r.queue {
		result, err := r.store.Record(items)
		if err != nil {
			logger.LogError("Price history write failed: " + err.Error())
			continue
		}
		logger.LogDebug(fmt.Sprintf(
			"Price history: %d new, %d unchanged, %d skipped, %d suspicious",
			result.Inserted, result.Unchanged, result.Skipped, result.Suspicious,
		))
	}
}

func (r *Recorder) runBackups() {
	defer r.working.Done()

	// A first copy shortly after start, so there is a consistent file to download even if the
	// service is redeployed more often than once a day.
	timer := time.NewTimer(startupBackupDelay)
	defer timer.Stop()
	for {
		select {
		case <-r.backups.Done():
			return
		case <-timer.C:
		}
		if err := r.store.Backup(r.backups); err != nil && r.backups.Err() == nil {
			logger.LogError("Price history backup failed: " + err.Error())
		}
		timer.Reset(backupInterval)
	}
}

// Record queues the products a user was shown. It never blocks: if the queue is full the
// readings are dropped, because history must not slow a search down.
func Record(shown []products.Schema) {
	if recorder == nil || len(shown) == 0 {
		return
	}

	items := make([]Item, 0, len(shown))
	for _, product := range shown {
		items = append(items, Item{
			Source:     product.Source,
			ID:         product.ID,
			Name:       product.Name,
			Link:       product.Link,
			Image:      product.Image,
			Unit:       product.Unit,
			UnitFactor: product.UnitFactor,
			Price:      product.Price,
			ListPrice:  product.ListPrice,
		})
	}

	recorder.mu.RLock()
	defer recorder.mu.RUnlock()
	if recorder.closed {
		logger.LogWarn("Price history is closed, dropping a batch")
		return
	}

	select {
	case recorder.queue <- items:
	default:
		logger.LogWarn("Price history queue is full, dropping a batch")
	}
}
