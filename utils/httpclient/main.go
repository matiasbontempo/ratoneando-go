package httpclient

import (
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	// maxPerStore is how many requests a store gets from us at the same time. Many visits at once look for many different
	// things, and without this each search would reach every store: they would answer worse, or block us.
	maxPerStore = 40

	// maxWait is how long a request waits for its turn. After it the search goes on without that store.
	maxWait = 3 * time.Second
)

// ErrBusy is the answer to the ones that waited and got no turn. Asking again would only make the line longer.
var ErrBusy = errors.New("too many requests waiting for this store")

// Client is used by every scraper. http.DefaultClient has no timeout, so a store that stops
// answering would hold a whole search open indefinitely.
var Client = &http.Client{Timeout: 8 * time.Second, Transport: &turns{}}

// turns limits how many requests each store gets at the same time.
type turns struct {
	// next sends the request. Without it, it is http.DefaultTransport.
	next http.RoundTripper

	mu     sync.Mutex
	stores map[string]chan struct{}
}

func (t *turns) store(host string) chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stores == nil {
		t.stores = map[string]chan struct{}{}
	}
	if t.stores[host] == nil {
		t.stores[host] = make(chan struct{}, maxPerStore)
	}
	return t.stores[host]
}

func (t *turns) RoundTrip(request *http.Request) (*http.Response, error) {
	store := t.store(request.URL.Host)
	patience := time.NewTimer(maxWait)
	defer patience.Stop()
	select {
	case store <- struct{}{}:
	case <-patience.C:
		return nil, ErrBusy
	case <-request.Context().Done():
		return nil, request.Context().Err()
	}

	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	response, err := next.RoundTrip(request)
	if err != nil {
		<-store
		return nil, err
	}
	// The turn ends when the answer was read, not when it starts to arrive.
	response.Body = &body{ReadCloser: response.Body, leave: sync.OnceFunc(func() { <-store })}
	return response, nil
}

type body struct {
	io.ReadCloser
	leave func()
}

func (b *body) Close() error {
	defer b.leave()
	return b.ReadCloser.Close()
}
