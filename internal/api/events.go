package api

import (
	"fmt"
	"net/http"
	"time"

	"hms/internal/store"
)

const heartbeat = 10 * time.Second

func (s *server) staffEvents(w http.ResponseWriter, r *http.Request) {
	_, token, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	s.stream(w, r, func(string) bool { return true }, func() bool {
		_, err := s.Store.SessionStaff(r.Context(), token)
		return err == nil
	})
}

func (s *server) displayEvents(w http.ResponseWriter, r *http.Request) {
	s.stream(w, r, func(topic string) bool { return topic == store.TopicQueue }, func() bool { return true })
}

// stream sends topic names as server-sent events until the browser leaves,
// falls behind, or is no longer allowed.
func (s *server) stream(w http.ResponseWriter, r *http.Request, wanted func(string) bool, allowed func() bool) {
	topics, cancel := s.Hub.Subscribe()
	defer cancel()
	out := http.NewResponseController(w)
	send := func(text string) bool {
		_ = out.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprint(w, text); err != nil {
			return false
		}
		return out.Flush() == nil
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	if !send("retry: 1000\n\n") {
		return
	}
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case topic, open := <-topics:
			// A staff change may have ended this session, so check at once.
			if !open || topic == store.TopicStaff && !allowed() {
				return
			}
			if wanted(topic) && !send("data: "+topic+"\n\n") {
				return
			}
		case <-beat.C:
			if !allowed() || !send(": still here\n\n") {
				return
			}
		}
	}
}
