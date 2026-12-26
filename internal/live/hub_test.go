package live

import (
	"testing"
	"time"
)

func TestSlowSubscriberDoesNotBlockOthers(t *testing.T) {
	h := NewHub()
	slow, _ := h.Subscribe()
	fast, cancel := h.Subscribe()
	defer cancel()
	done := make(chan struct{})
	go func() {
		for range buffer * 3 {
			h.Publish("beds")
			<-fast
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("publishing was blocked by a slow subscriber")
	}
	n := 0
	for range slow { // ends because the hub dropped it
		n++
	}
	if n != buffer {
		t.Fatalf("slow subscriber got %d", n)
	}
}

func TestCloseEndsSubscriptions(t *testing.T) {
	h := NewHub()
	ch, cancel := h.Subscribe()
	h.Close()
	cancel() // must not panic
	if _, open := <-ch; open {
		t.Fatal("still open")
	}
	h.Publish("beds")
}
