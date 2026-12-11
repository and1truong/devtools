package rpc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fake is a service with every shape of method the dispatcher supports.
type Fake struct {
	started chan struct{}
	release chan struct{}
}

type Pair struct {
	A string `json:"a"`
	B int    `json:"b"`
}

func (*Fake) Echo(s string) string { return s }
func (*Fake) None()                {}
func (*Fake) OnlyErr(fail bool) error {
	if fail {
		return errors.New("failed on purpose")
	}
	return nil
}
func (*Fake) Two(a string, b int) (Pair, error)           { return Pair{a, b}, nil }
func (*Fake) List(empty bool) []string                    { return nil }
func (*Fake) Map() map[string]int                         { return nil }
func (*Fake) Wait(d time.Duration) time.Duration          { return d }
func (*Fake) Variadic(id string, rest ...string) []string { return append([]string{id}, rest...) }
func (*Fake) Panics()                                     { panic("boom Bearer abcdefghijklmnopqrstuvwxyz0123456789ABCD") }

// Bad is a result whose encoding panics.
type Bad struct{}

func (Bad) MarshalJSON() ([]byte, error) {
	panic("encode boom Bearer abcdefghijklmnopqrstuvwxyz0123456789ABCD")
}

func (*Fake) BadResult() Bad { return Bad{} }
func (*Fake) Leaky() error {
	return errors.New("token sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789 leaked")
}
func (*Fake) Ctx(ctx context.Context, x string) (string, error) {
	if ctx == nil {
		return "", errors.New("no context")
	}
	return "ctx:" + x, nil
}
func (f *Fake) Create(ctx context.Context) error {
	f.started <- struct{}{}
	select {
	case <-f.release:
	case <-ctx.Done():
	}
	return nil
}

func call(t *testing.T, d *Dispatcher, service, name, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/rpc/"+service+"/"+name, strings.NewReader(body))
	w := httptest.NewRecorder()
	d.Handle(w, r, service, name)
	return w
}

func newFake(t *testing.T, opts ...Option) (*Dispatcher, *Fake) {
	t.Helper()
	f := &Fake{started: make(chan struct{}, 8), release: make(chan struct{})}
	d := New(opts...)
	if err := d.Register(f); err != nil {
		t.Fatal(err)
	}
	return d, f
}

func TestCalls(t *testing.T) {
	d, _ := newFake(t)
	for _, c := range []struct {
		name, body string
		status     int
		want       string
	}{
		{"Echo", `["hi"]`, 200, `"hi"`},
		{"Echo", `[]`, 200, `""`}, // a missing argument is a zero value
		{"Echo", `["a","extra"]`, 200, `"a"`},
		{"None", `[]`, 200, `null`},
		{"OnlyErr", `[false]`, 200, `null`},
		{"OnlyErr", `[true]`, 422, `{"error":"failed on purpose"}`},
		{"Two", `["x",3]`, 200, `{"a":"x","b":3}`},
		{"Two", `["x"]`, 200, `{"a":"x","b":0}`},
		{"List", `[true]`, 200, `[]`}, // v2: a nil slice is [] and not null
		{"Map", `[]`, 200, `{}`},
		{"Wait", `[1500]`, 200, `1500`}, // durations as nanoseconds
		{"Variadic", `["a"]`, 200, `["a"]`},
		{"Variadic", `["a","b","c"]`, 200, `["a","b","c"]`},
		{"Ctx", `["z"]`, 200, `"ctx:z"`},
		{"Nope", `[]`, 404, `{"error":"unknown method"}`},
		{"Echo", `[5]`, 400, ""},
		{"Two", `["x","y"]`, 400, ""},
		{"Echo", `{"a":1}`, 400, ""},
		{"Echo", ``, 400, ""},
		{"Echo", `["unterminated`, 400, ""},
	} {
		w := call(t, d, "Fake", c.name, c.body)
		if w.Code != c.status {
			t.Errorf("%s %s: status %d, body %s", c.name, c.body, w.Code, w.Body)
			continue
		}
		if c.want != "" && w.Body.String() != c.want {
			t.Errorf("%s %s: body %s, want %s", c.name, c.body, w.Body, c.want)
		}
		if c.status == 400 && !strings.Contains(w.Body.String(), "invalid argument") {
			t.Errorf("%s %s: body %s", c.name, c.body, w.Body)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q", c.name, got)
		}
		if got := w.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("%s: Content-Type %q", c.name, got)
		}
	}
	if w := call(t, d, "Other", "Echo", `[]`); w.Code != 404 {
		t.Errorf("unknown service: %d", w.Code)
	}
}

func TestInvalidUTF8ArgumentIsAccepted(t *testing.T) {
	d, _ := newFake(t)
	// Half of a surrogate pair, as JSON.stringify writes a cut emoji.
	w := call(t, d, "Fake", "Echo", `["a\ud83d"]`)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "�") {
		t.Errorf("body %s", w.Body)
	}
}

func TestMethodsAndArity(t *testing.T) {
	d, _ := newFake(t)
	got := map[string]int{}
	for _, m := range d.Methods() {
		got[m.Name] = m.Params
	}
	for name, params := range map[string]int{"Fake.Echo": 1, "Fake.None": 0, "Fake.Two": 2, "Fake.Ctx": 1, "Fake.Create": 0, "Fake.Variadic": 2} {
		if got[name] != params {
			t.Errorf("%s: %d params, want %d (all: %v)", name, got[name], params, got)
		}
	}
}

func TestRegisterRefusals(t *testing.T) {
	d := New()
	if err := d.Register(nil); err == nil {
		t.Error("nil registered")
	}
	if err := d.Register(&Fake{}); err != nil {
		t.Fatal(err)
	}
	if err := d.Register(&Fake{}); err == nil {
		t.Error("registered twice")
	}
	if err := d.Register(struct{}{}); err == nil {
		t.Error("a type with no methods registered")
	}
}

func TestContextIsTheRequestsAndCancels(t *testing.T) {
	d, f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest(http.MethodPost, "/rpc/Fake/Create", strings.NewReader(`[]`)).WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { d.Handle(w, r, "Fake", "Create"); close(done) }()
	<-f.started
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the call did not end when the request was canceled")
	}
}

func TestBodyLimit(t *testing.T) {
	d, _ := newFake(t, WithMaxBody(16))
	w := call(t, d, "Fake", "Echo", `["`+strings.Repeat("a", 64)+`"]`)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if w := call(t, d, "Fake", "Echo", `["ok"]`); w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
}

func TestDefaultBodyLimitIsOneMiB(t *testing.T) {
	if MaxBody != 1<<20 {
		t.Fatalf("MaxBody = %d", MaxBody)
	}
	d, _ := newFake(t)
	w := call(t, d, "Fake", "Echo", `["`+strings.Repeat("a", MaxBody)+`"]`)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d", w.Code)
	}
}

func TestCreateSemaphore(t *testing.T) {
	d, f := newFake(t, WithLimits(map[string]Limit{"Fake.Create": {Max: 3, Refusal: "Three insights are being generated already; wait for one to finish."}}))
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); call(t, d, "Fake", "Create", `[]`) }()
	}
	for range 3 {
		<-f.started
	}
	w := call(t, d, "Fake", "Create", `[]`)
	if w.Code != http.StatusUnprocessableEntity ||
		w.Body.String() != `{"error":"Three insights are being generated already; wait for one to finish."}` {
		t.Fatalf("4th call: %d %s", w.Code, w.Body)
	}
	// Other methods are not limited.
	if w := call(t, d, "Fake", "Echo", `["x"]`); w.Code != 200 {
		t.Fatalf("Echo: %d", w.Code)
	}
	close(f.release)
	wg.Wait()
	// A slot is free again once a call ends.
	go func() { <-f.started }()
	if w := call(t, d, "Fake", "Create", `[]`); w.Code != 200 {
		t.Fatalf("after release: %d %s", w.Code, w.Body)
	}
}

func TestDefaultLimitIsInsightsCreate(t *testing.T) {
	l, ok := DefaultLimits["Insights.Create"]
	if !ok || l.Max != 3 || len(DefaultLimits) != 1 {
		t.Fatalf("DefaultLimits = %v", DefaultLimits)
	}
}
