package httpclient

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// slowStores answer after a while, and know how many requests each one had at once.
type slowStores struct {
	answer time.Duration

	mu   sync.Mutex
	now  map[string]int
	peak map[string]int
}

func (s *slowStores) RoundTrip(request *http.Request) (*http.Response, error) {
	host := request.URL.Host
	s.mu.Lock()
	s.now[host]++
	s.peak[host] = max(s.peak[host], s.now[host])
	s.mu.Unlock()

	time.Sleep(s.answer)

	s.mu.Lock()
	s.now[host]--
	s.mu.Unlock()
	if request.URL.Path == "/broken" {
		return nil, errors.New("connection reset")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

// visit sends many requests at once and tells how many were answered by each store.
func visit(client *http.Client, count int, path string, hosts ...string) map[string]int {
	var mu sync.Mutex
	answered := map[string]int{}
	var wg sync.WaitGroup
	for _, host := range hosts {
		for range count {
			wg.Go(func() {
				response, err := client.Get("https://" + host + path)
				if err != nil {
					return
				}
				io.Copy(io.Discard, response.Body)
				response.Body.Close()
				mu.Lock()
				answered[host]++
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	return answered
}

func TestAStoreNeverGetsTooManyRequestsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stores := &slowStores{answer: time.Second, now: map[string]int{}, peak: map[string]int{}}
		client := &http.Client{Transport: &turns{next: stores}}

		// The ones that wait get their answer too, and each store has its own turns.
		answered := visit(client, 3*maxPerStore, "/", "disco", "vea")
		for _, host := range []string{"disco", "vea"} {
			if stores.peak[host] != maxPerStore {
				t.Errorf("%s got %d at once, want %d", host, stores.peak[host], maxPerStore)
			}
			if answered[host] != 3*maxPerStore {
				t.Errorf("%s answered %d of %d", host, answered[host], 3*maxPerStore)
			}
		}

		// With far too many, the last ones don't wait forever.
		start := time.Now()
		if answered := visit(client, 50*maxPerStore, "/", "disco")["disco"]; answered == 50*maxPerStore {
			t.Error("all of them were answered")
		}
		if waited := time.Since(start); waited > maxWait+2*stores.answer {
			t.Errorf("the last one waited %s", waited)
		}

		// A request that fails gives its turn back.
		visit(client, 3*maxPerStore, "/broken", "vea")
		if answered := visit(client, maxPerStore, "/", "vea")["vea"]; answered != maxPerStore {
			t.Errorf("after the failures vea answered %d of %d", answered, maxPerStore)
		}
	})
}

// A client without a timeout lets one stalled store hold a search open forever.
func TestClientHasASensibleTimeout(t *testing.T) {
	if Client.Timeout <= 0 || Client.Timeout > 15*time.Second {
		t.Fatalf("expected a timeout between 0 and 15s, got %s", Client.Timeout)
	}
}
