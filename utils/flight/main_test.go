package flight

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheSameKeyIsAskedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var group Group[string]
		var asked atomic.Int64
		ask := func(key string) string {
			return group.Do(key, func() string {
				asked.Add(1)
				time.Sleep(time.Second)
				return "prices of " + key
			})
		}

		var wg sync.WaitGroup
		for i := range 300 {
			key := []string{"arroz", "yerba", "leche"}[i%3]
			wg.Go(func() {
				if got := ask(key); got != "prices of "+key {
					t.Errorf("%s got %q", key, got)
				}
			})
		}
		wg.Wait()
		if asked.Load() != 3 {
			t.Errorf("asked %d times, want 3", asked.Load())
		}

		// Nothing is kept: that is for the cache.
		ask("arroz")
		if asked.Load() != 4 {
			t.Errorf("a later search was not asked again")
		}
	})
}

func TestAPanicDoesNotLeaveTheOthersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var group Group[string]
		go func() {
			defer func() { recover() }()
			group.Do("arroz", func() string {
				time.Sleep(time.Second)
				panic("broken")
			})
		}()
		synctest.Wait()
		if got := group.Do("arroz", func() string { return "prices" }); got != "prices" {
			t.Errorf("got %q", got)
		}
	})
}
