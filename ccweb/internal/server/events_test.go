package server

import (
	"bufio"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"devtools/core/insights"

	"ccweb/internal/rpc"
)

// live is a server on a real loopback port, for the tests that stream.
type live struct {
	t       *testing.T
	s       *Server
	hub     *Hub
	secrets Secrets
	port    int
	done    chan error
}

func startLive(t *testing.T) *live {
	t.Helper()
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Port(ln)
	if err != nil {
		t.Fatal(err)
	}
	secrets, err := NewSecrets()
	if err != nil {
		t.Fatal(err)
	}
	hub := newHubAt(0)
	hub.KeepAlive = time.Hour
	s := New(Config{Port: p, Secrets: secrets, Dist: fstest.MapFS{"index.html": {Data: []byte("x")}}, RPC: rpc.New(), Hub: hub})
	l := &live{t: t, s: s, hub: hub, secrets: secrets, port: p, done: make(chan error, 1)}
	go func() { l.done <- s.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.Shutdown(ctx)
	})
	return l
}

func (l *live) url(path string) string { return "http://127.0.0.1:" + strconv.Itoa(l.port) + path }

// open requests /events with the cookie and returns the response.
func (l *live) open(ctx context.Context, path string, signedIn bool, header map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url(path), nil)
	if err != nil {
		return nil, err
	}
	if signedIn {
		req.AddCookie(&http.Cookie{Name: CookieName(l.port), Value: l.secrets.cookie})
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return http.DefaultClient.Do(req)
}

// frames reads an event stream, one frame (the lines up to a blank one) at a time.
func frames(resp *http.Response) <-chan string {
	ch := make(chan string, 64)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(resp.Body)
		var frame []string
		for sc.Scan() {
			if sc.Text() == "" {
				ch <- strings.Join(frame, "|")
				frame = nil
				continue
			}
			frame = append(frame, sc.Text())
		}
	}()
	return ch
}

func next(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case f, ok := <-ch:
		if !ok {
			return "<closed>"
		}
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("no frame within 5 s")
		return ""
	}
}

func progress(file, state string) insights.InsightProgress {
	return insights.InsightProgress{File: file, Kind: "summary", State: state}
}

func TestEventsNeedTheCookieAndTheSite(t *testing.T) {
	l := startLive(t)
	resp, err := l.open(context.Background(), "/events", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("no cookie: %d", resp.StatusCode)
	}
	resp, err = l.open(context.Background(), "/events", true, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("cross-site: %d", resp.StatusCode)
	}
}

func TestEventsStreamHeadersAndLiveEvents(t *testing.T) {
	l := startLive(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := l.open(ctx, "/events", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	for name, want := range map[string]string{
		"Content-Type": "text/event-stream", "Cache-Control": "no-store", "X-Accel-Buffering": "no",
		"Content-Security-Policy": CSP(l.port),
	} {
		if got := resp.Header.Get(name); got != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	ch := frames(resp)
	if f := next(t, ch); f != ": connected" {
		t.Fatalf("first frame %q", f)
	}
	l.hub.PublishInsight(progress("a.jsonl", "running"))
	l.hub.PublishInsight(progress("a.jsonl", "done"))
	if f := next(t, ch); f != `id: 1|event: InsightProgress|data: {"file":"a.jsonl","kind":"summary","state":"running"}` {
		t.Errorf("frame 1: %q", f)
	}
	if f := next(t, ch); !strings.HasPrefix(f, "id: 2|event: InsightProgress|") || !strings.Contains(f, `"state":"done"`) {
		t.Errorf("frame 2: %q", f)
	}
}

func TestEventsReplayAfterAnId(t *testing.T) {
	l := startLive(t)
	for i := range 5 {
		l.hub.PublishInsight(progress("f"+strconv.Itoa(i), "running"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, c := range []struct {
		name   string
		path   string
		header map[string]string
		first  string
	}{
		{"?after=", "/events?after=3", nil, "id: 4|"},
		{"Last-Event-ID", "/events", map[string]string{"Last-Event-ID": "4"}, "id: 5|"},
		// The header of a reconnect wins over the first URL's ?after=.
		{"both", "/events?after=1", map[string]string{"Last-Event-ID": "4"}, "id: 5|"},
	} {
		resp, err := l.open(ctx, c.path, true, c.header)
		if err != nil {
			t.Fatal(err)
		}
		ch := frames(resp)
		next(t, ch) // connected
		if f := next(t, ch); !strings.HasPrefix(f, c.first) {
			t.Errorf("%s: %q, want prefix %q", c.name, f, c.first)
		}
		resp.Body.Close()
	}
	// Nothing is replayed without an id, nor when the browser is up to date.
	resp, err := l.open(ctx, "/events?after=5", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	ch := frames(resp)
	next(t, ch)
	l.hub.PublishInsight(progress("new", "done"))
	if f := next(t, ch); !strings.HasPrefix(f, "id: 6|") {
		t.Errorf("up to date: %q", f)
	}
}

func TestEventsResetWhenTheIdIsOutsideTheRing(t *testing.T) {
	h := newHubAt(0)
	for range ringSize + 44 { // ids 1..300; the ring holds 45..300
		h.Publish("E", 1)
	}
	for _, c := range []struct {
		after  uint64
		reset  bool
		replay int
	}{
		{0, true, 0}, {43, true, 0}, {44, false, 256}, {299, false, 1}, {300, false, 0}, {301, true, 0}, {99999, true, 0},
	} {
		sub, replay, reset, err := h.subscribe(&c.after)
		if err != nil {
			t.Fatal(err)
		}
		if reset != c.reset || len(replay) != c.replay {
			t.Errorf("after=%d: reset %v replay %d, want %v %d", c.after, reset, len(replay), c.reset, c.replay)
		}
		h.unsubscribe(sub)
	}
	// No id: live only. An empty hub and an id from a previous run: reset.
	if _, replay, reset, _ := h.subscribe(nil); reset || replay != nil {
		t.Errorf("no id: reset %v replay %d", reset, len(replay))
	}
	empty := newHubAt(0)
	one := uint64(1)
	if _, _, reset, _ := empty.subscribe(&one); !reset {
		t.Error("an id from before a restart did not reset")
	}
}

// After a restart the ids of the new run are above those of the old one, so a
// tab that heard N before is told to reset whatever N was, and is never given
// the new run's first events as if they were after N.
func TestEventsIdsDoNotRestartWithTheServer(t *testing.T) {
	old := NewHub()
	for range 50 {
		old.Publish("E", 1)
	}
	heard := old.last
	time.Sleep(5 * time.Millisecond)
	fresh := NewHub()
	for range 60 { // more than the old run's 50: a restart from 1 would overlap
		fresh.Publish("E", 1)
	}
	if fresh.ring[0].ID <= heard {
		t.Fatalf("new ids start at %d, not above %d", fresh.ring[0].ID, heard)
	}
	sub, replay, reset, err := fresh.subscribe(&heard)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.unsubscribe(sub)
	if !reset || len(replay) != 0 {
		t.Errorf("reset %v replay %d, want a reset and no replay", reset, len(replay))
	}
	if n := len(strconv.FormatUint(fresh.last, 10)); n > 16 || fresh.last >= 1<<53 {
		t.Errorf("ids have %d digits: events.ts accepts 16 and JS numbers 2^53", n)
	}
}

func TestEventsResetFrame(t *testing.T) {
	l := startLive(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := l.open(ctx, "/events?after=99999", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	ch := frames(resp)
	next(t, ch)
	if f := next(t, ch); f != "event: reset|data: {}" {
		t.Errorf("frame %q", f)
	}
}

func TestEventsSeventeenthStreamIs503(t *testing.T) {
	l := startLive(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var open []*http.Response
	for i := range maxStreams {
		resp, err := l.open(ctx, "/events", true, nil)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("stream %d: %v %v", i+1, resp, err)
		}
		next(t, frames(resp))
		open = append(open, resp)
	}
	resp, err := l.open(ctx, "/events", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("17th stream: %d", resp.StatusCode)
	}
	// A slot frees up when a stream goes away.
	open[0].Body.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := l.open(ctx, "/events", true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode == 200 {
			resp.Body.Close()
			break
		}
		resp.Body.Close()
		if time.Now().After(deadline) {
			t.Fatal("the slot was not freed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, r := range open {
		r.Body.Close()
	}
}

func TestEventsKeepAlive(t *testing.T) {
	l := startLive(t)
	l.hub.KeepAlive = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := l.open(ctx, "/events", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	ch := frames(resp)
	next(t, ch)
	if f := next(t, ch); f != ": keep-alive" {
		t.Errorf("frame %q", f)
	}
}

func TestShutdownEndsStreams(t *testing.T) {
	l := startLive(t)
	resp, err := l.open(context.Background(), "/events", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	ch := frames(resp)
	next(t, ch)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := l.s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if f := next(t, ch); f != "<closed>" {
		t.Errorf("frame %q", f)
	}
	if err := <-l.done; err != ErrServerClosed {
		t.Errorf("Serve returned %v", err)
	}
}

func TestSlowStreamIsDroppedNotWaitedFor(t *testing.T) {
	h := newHubAt(0)
	sub, _, _, err := h.subscribe(nil)
	if err != nil {
		t.Fatal(err)
	}
	for range subscriberBuffer + 1 {
		if err := h.Publish("E", 1); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-sub.done:
	default:
		t.Fatal("a stream that fell behind was kept")
	}
	// The others go on.
	other, _, _, _ := h.subscribe(nil)
	h.Publish("E", 2)
	select {
	case e := <-other.ch:
		if e.ID != subscriberBuffer+2 {
			t.Errorf("id %d", e.ID)
		}
	default:
		t.Error("no event")
	}
}

func TestPublishAfterCloseAndSubscribeAfterClose(t *testing.T) {
	h := newHubAt(0)
	h.Close()
	if err := h.Publish("E", 1); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := h.subscribe(nil); err != errClosed {
		t.Errorf("subscribe: %v", err)
	}
}
