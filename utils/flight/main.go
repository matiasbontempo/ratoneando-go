package flight

import "sync"

// Group makes the people who ask for the same thing at the same time share one answer.
type Group[T any] struct {
	mu    sync.Mutex
	calls map[string]*call[T]
}

type call[T any] struct {
	done   chan struct{}
	answer T
	ok     bool
}

// Do runs get, or waits for the answer of the one that is already running for that key. The answer is shared, so nobody
// can change it.
func (g *Group[T]) Do(key string, get func() T) T {
	g.mu.Lock()
	if running, found := g.calls[key]; found {
		g.mu.Unlock()
		<-running.done
		if !running.ok {
			return get() // the one that was running panicked
		}
		return running.answer
	}
	running := &call[T]{done: make(chan struct{})}
	if g.calls == nil {
		g.calls = map[string]*call[T]{}
	}
	g.calls[key] = running
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(running.done)
	}()
	running.answer = get()
	running.ok = true
	return running.answer
}
