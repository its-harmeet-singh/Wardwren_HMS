// Package live tells connected browsers which part of the hospital changed.
package live

import "sync"

const buffer = 64

type Hub struct {
	mu     sync.Mutex
	subs   map[chan string]struct{}
	closed bool
}

func NewHub() *Hub { return &Hub{subs: map[chan string]struct{}{}} }

// Subscribe returns a channel of topics. It is closed when the hub shuts down
// or when the subscriber falls too far behind; the browser then reconnects and
// reloads.
func (h *Hub) Subscribe() (topics <-chan string, cancel func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan string, buffer)
	if h.closed {
		close(ch)
		return ch, func() {}
	}
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.drop(ch)
	}
}

// Publish never waits for a slow subscriber.
func (h *Hub) Publish(topic string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- topic:
		default:
			h.drop(ch)
		}
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		h.drop(ch)
	}
}

func (h *Hub) drop(ch chan string) {
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}
