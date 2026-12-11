package server

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"devtools/core/insights"
	"devtools/core/redact"

	"ccweb/internal/rpc"
)

const (
	// ringSize is how many events a reconnecting stream can still be given.
	ringSize = 256
	// maxStreams is how many streams the hub serves at once (WR14, WR15).
	maxStreams = 16
	// subscriberBuffer is how many events may wait for a slow stream; one
	// that falls further behind is closed and reconnects with its last id.
	subscriberBuffer = 64
	// keepAlive is the time between comment lines on an idle stream.
	keepAlive = 25 * time.Second
)

// Event is one event of the stream.
type Event struct {
	ID   uint64
	Name string
	Data []byte // one line of JSON
}

type subscriber struct {
	ch   chan Event
	done chan struct{} // closed when the hub drops the subscriber
}

// Hub numbers events, keeps the last ones and streams them to the browsers
// (docs/ccweb/01-architecture.md section 7).
type Hub struct {
	// KeepAlive is the idle time between comment lines; set it before use.
	KeepAlive time.Duration

	mu     sync.Mutex
	last   uint64
	ring   []Event
	subs   map[*subscriber]struct{}
	closed bool
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{KeepAlive: keepAlive, subs: map[*subscriber]struct{}{}}
}

// Publish sends the event to every stream. It never blocks: a stream that
// cannot keep up is dropped.
func (h *Hub) Publish(name string, v any) error {
	data, err := rpc.Marshal(v)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.last++
	e := Event{ID: h.last, Name: name, Data: data}
	h.ring = append(h.ring, e)
	if len(h.ring) > ringSize {
		h.ring = append(h.ring[:0], h.ring[len(h.ring)-ringSize:]...)
	}
	for sub := range h.subs {
		select {
		case sub.ch <- e:
		default:
			h.dropLocked(sub)
		}
	}
	return nil
}

// PublishInsight reports the progress of the generation of an insight. It is
// the Progress of appcore.Env.
func (h *Hub) PublishInsight(p insights.InsightProgress) {
	if err := h.Publish("InsightProgress", p); err != nil {
		log.Printf("reporting the progress of an insight: %s", redact.String(err.Error()))
	}
}

// Close ends every stream and refuses new ones.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for sub := range h.subs {
		h.dropLocked(sub)
	}
}

func (h *Hub) dropLocked(sub *subscriber) {
	if _, ok := h.subs[sub]; ok {
		delete(h.subs, sub)
		close(sub.done)
	}
}

func (h *Hub) unsubscribe(sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropLocked(sub)
}

// subscribe registers a stream and returns, under one lock, the events it
// missed. reset is true when the id it last heard is older than the ring, or
// newer than anything this run has sent (the server restarted).
func (h *Hub) subscribe(after *uint64) (sub *subscriber, replay []Event, reset bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, nil, false, errClosed
	}
	if len(h.subs) >= maxStreams {
		return nil, nil, false, errTooManyStreams
	}
	if after != nil {
		first := h.last + 1
		if len(h.ring) > 0 {
			first = h.ring[0].ID
		}
		if *after > h.last || *after+1 < first {
			reset = true
		} else {
			for _, e := range h.ring {
				if e.ID > *after {
					replay = append(replay, e)
				}
			}
		}
	}
	sub = &subscriber{ch: make(chan Event, subscriberBuffer), done: make(chan struct{})}
	h.subs[sub] = struct{}{}
	return sub, replay, reset, nil
}

type hubError string

func (e hubError) Error() string { return string(e) }

const (
	errClosed         = hubError("shutting down")
	errTooManyStreams = hubError("too many event streams")
)

// lastEventID is the id the browser heard last: the header of a reconnect,
// else ?after=.
func lastEventID(r *http.Request) *uint64 {
	for _, v := range []string{r.Header.Get("Last-Event-ID"), r.URL.Query().Get("after")} {
		if v == "" {
			continue
		}
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			return &id
		}
	}
	return nil
}

// serve is GET /events. The caller has checked the cookie and the site.
func (h *Hub) serve(w http.ResponseWriter, r *http.Request) {
	sub, replay, reset, err := h.subscribe(lastEventID(r))
	if err != nil {
		noStore(w.Header())
		status := http.StatusServiceUnavailable
		rpc.WriteError(w, status, err.Error())
		return
	}
	defer h.unsubscribe(sub)

	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	noStore(hd)
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	write := func(format string, args ...any) bool {
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	// A first line, so that the browser's open event fires at once.
	if !write(": connected\n\n") {
		return
	}
	if reset && !write("event: reset\ndata: {}\n\n") {
		return
	}
	send := func(e Event) bool { return write("id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Name, e.Data) }
	for _, e := range replay {
		if !send(e) {
			return
		}
	}
	idle := time.NewTicker(h.KeepAlive)
	defer idle.Stop()
	for {
		select {
		case e := <-sub.ch:
			if !send(e) {
				return
			}
			idle.Reset(h.KeepAlive)
		case <-idle.C:
			if !write(": keep-alive\n\n") {
				return
			}
		case <-sub.done:
			return
		case <-r.Context().Done():
			return
		}
	}
}
