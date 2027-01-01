package controllers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"

	"ratoneando/config"
	"ratoneando/utils/cache"
	"ratoneando/utils/httpclient"
	"ratoneando/utils/logger"
)

// When many people look for the same thing before it is in the cache, each store is asked only once and everybody gets
// the same answer.
func TestTheSameSearchAtTheSameTimeAsksEachStoreOnce(t *testing.T) {
	previousLogger, previousTransport, previousCache, env := logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV
	t.Cleanup(func() {
		logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV = previousLogger, previousTransport, previousCache, env
	})
	logger.Logger = zerolog.New(io.Discard)
	config.ENV = "debug"
	cache.Client = (&memory{kept: map[string]string{}}).client()

	var mu sync.Mutex
	asked, lookups := map[string]int{}, map[string]int{}
	httpclient.Client.Transport = transport(func(r *http.Request) string {
		isRegion := strings.Contains(r.URL.Path, "/checkout/")
		mu.Lock()
		if isRegion {
			lookups[r.URL.Host]++
		} else {
			asked[r.URL.Host]++
		}
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		if isRegion {
			return `[{"sellers":[{"id":"branch","name":"Sucursal"}]}]`
		}
		return riceAt(r.URL.Host, 100)
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", NormalizedScraper)

	for target, stores := range map[string]int{"/?q=arroz": 6, "/?q=arroz&country=uy": 4, "/?q=arroz&cp=5009": 6} {
		clear(asked)
		answers := make([]string, 40)
		var wg sync.WaitGroup
		for i := range answers {
			wg.Go(func() {
				answer := httptest.NewRecorder()
				router.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, target, nil))
				answers[i] = answer.Body.String()
			})
		}
		wg.Wait()

		if len(asked) != stores {
			t.Errorf("%s asked %d stores, want %d", target, len(asked), stores)
		}
		for host, times := range asked {
			if times != 1 {
				t.Errorf("%s asked %s %d times", target, host, times)
			}
		}
		for host, times := range lookups {
			if times != 1 {
				t.Errorf("%s asked %s for its branches %d times", target, host, times)
			}
		}
		for _, answer := range answers {
			if answer != answers[0] || !strings.Contains(answer, `"price"`) {
				t.Fatalf("%s gave two answers, or an empty one: %.200s", target, answer)
			}
		}
	}
}
