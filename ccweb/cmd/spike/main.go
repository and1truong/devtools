// Command spike is the W0 browser spike of ccweb (docs/ccweb/03-slices.md, W0).
//
// It serves an "app" page on 127.0.0.1:N with the WR6 headers and two fake
// artifact hosts h<16 hex>.localhost:N with the WR7 headers, then records what
// each browser does with them. Standard library only. It is a throwaway
// instrument: it listens on loopback by design (ccweb's WR1 rule for the real
// server lives in ccweb/internal/server).
//
//	go run ./cmd/spike [-port N] [-v6]
//	go run ./cmd/spike -selfcheck
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"text/template"
	"time"
)

//go:embed pages
var pagesFS embed.FS

const (
	// ccviewer's R4 frame sandbox flags (ArtifactFrame.tsx).
	sandboxFlags = "allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads"

	// WR6: the app page's Content-Security-Policy, with the real port twice.
	appCSPFormat = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: http://*.localhost:%d; frame-src http://*.localhost:%d blob: data:; " +
		"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

	// WR7: only the app and the artifact itself may frame an artifact page.
	artifactCSPFormat = "frame-ancestors 'self' http://127.0.0.1:%d"
)

var artifactHostRE = regexp.MustCompile(`^h[0-9a-f]{16}\.localhost$`)

// artifact is one fake artifact. Red is the colour its style.css gives #s5box.
type artifact struct {
	Name, ID, Label string
	Red             int
}

var artifacts = []artifact{
	{Name: "A", ID: "alpha", Label: "h00000000000000aa", Red: 11},
	{Name: "B", ID: "bravo", Label: "h00000000000000bb", Red: 22},
}

// record is one line of results.jsonl.
type record struct {
	Time         string   `json:"time"`
	Ms           int64    `json:"ms"`
	Browser      string   `json:"browser"`
	Host         string   `json:"host"`
	Listener     string   `json:"listener"`
	Probe        string   `json:"probe"`
	Result       string   `json:"result"`
	CookieSeen   bool     `json:"cookieSeen"`
	CookieNames  []string `json:"cookieNames"`
	Origin       string   `json:"origin"`
	SecFetchSite string   `json:"secFetchSite"`
	SecFetchMode string   `json:"secFetchMode"`
}

// requestRecord is one line of requests.jsonl: every request, whatever it was.
type requestRecord struct {
	Ms             int64    `json:"ms"`
	Browser        string   `json:"browser"`
	Listener       string   `json:"listener"`
	Host           string   `json:"host"`
	Method         string   `json:"method"`
	Path           string   `json:"path"`
	Status         int      `json:"status"`
	CookieSeen     bool     `json:"cookieSeen"`
	CookieNames    []string `json:"cookieNames"`
	Origin         string   `json:"origin"`
	SecFetchSite   string   `json:"secFetchSite"`
	SecFetchMode   string   `json:"secFetchMode"`
	SecFetchDest   string   `json:"secFetchDest"`
	ServiceWorker  string   `json:"serviceWorker"`
	ContentLength  int64    `json:"contentLength"`
	RequestContent string   `json:"contentType"`
}

// jsonl appends one JSON value per line to a file.
type jsonl struct {
	mu sync.Mutex
	f  *os.File
}

func (j *jsonl) write(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.f.Write(append(b, '\n'))
}

// store keeps the results in memory (for /results and /seen) and in the file.
type store struct {
	file *jsonl
	mu   sync.Mutex
	all  []record
}

const maxInMemory = 5000

func (s *store) add(rec record) {
	s.file.write(rec)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = append(s.all, rec)
	if len(s.all) > maxInMemory {
		s.all = append([]record(nil), s.all[len(s.all)-maxInMemory:]...)
	}
}

func (s *store) snapshot() []record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]record{}, s.all...)
}

func (s *store) seen(probe string, sinceMs int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.all {
		if r.Probe == probe && r.Ms >= sinceMs {
			return true
		}
	}
	return false
}

// app is the whole server: one handler for the app host and the artifact hosts.
type app struct {
	port       int
	portStr    string
	appHost    string
	cookieName string
	cookieVal  string
	appCSP     string
	artCSP     string
	tmpl       *template.Template
	results    *store
	requests   *jsonl
	sse        atomic.Int64
	done       chan struct{}
	closeOnce  sync.Once
}

func newApp(port int, dir string) (*app, error) {
	tmpl, err := template.ParseFS(pagesFS, "pages/*.html", "pages/script.js", "pages/style.css")
	if err != nil {
		return nil, err
	}
	rf, err := os.OpenFile(dir+"/results.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	qf, err := os.OpenFile(dir+"/requests.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	val, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	return &app{
		port:       port,
		portStr:    strconv.Itoa(port),
		appHost:    "127.0.0.1:" + strconv.Itoa(port),
		cookieName: "spike_" + strconv.Itoa(port),
		cookieVal:  val,
		appCSP:     fmt.Sprintf(appCSPFormat, port, port),
		artCSP:     fmt.Sprintf(artifactCSPFormat, port),
		tmpl:       tmpl,
		results:    &store{file: &jsonl{f: rf}},
		requests:   &jsonl{f: qf},
		done:       make(chan struct{}),
	}, nil
}

func (a *app) close() {
	a.closeOnce.Do(func() { close(a.done) })
}

func (a *app) artifactURL(art artifact) string {
	return fmt.Sprintf("http://%s.localhost:%d/a/%s/", art.Label, a.port, art.ID)
}

// ---------------------------------------------------------------- dispatch

type hostKind int

const (
	hostBad hostKind = iota
	hostApp
	hostArtifact
)

// classify is WR2: exactly 127.0.0.1:P, or h<16 hex>.localhost:P (lower-cased).
func (a *app) classify(host string) (hostKind, string) {
	h := strings.ToLower(host)
	if h == a.appHost {
		return hostApp, ""
	}
	name, port, ok := strings.Cut(h, ":")
	if !ok || port != a.portStr || !artifactHostRE.MatchString(name) {
		return hostBad, ""
	}
	return hostArtifact, strings.TrimSuffix(name, ".localhost")
}

func (a *app) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := &statusWriter{ResponseWriter: rw, a: a, r: r}
	defer w.finish()
	if r.URL.Host != "" && !strings.EqualFold(r.URL.Host, r.Host) {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	kind, label := a.classify(r.Host)
	switch kind {
	case hostApp:
		a.serveApp(w, r)
	case hostArtifact:
		a.serveArtifact(w, r, label)
	default:
		w.WriteHeader(http.StatusMisdirectedRequest)
	}
}

// statusWriter remembers the status for requests.jsonl and logs the request as
// soon as its header is sent (so a long SSE stream is logged when it starts).
type statusWriter struct {
	http.ResponseWriter
	a      *app
	r      *http.Request
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.a.logRequest(w.r, code)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) finish() {
	if w.status == 0 {
		w.status = http.StatusOK
		w.a.logRequest(w.r, http.StatusOK)
	}
}

// ---------------------------------------------------------------- recording

func browserOf(ua string) string {
	switch {
	case strings.Contains(ua, "Firefox/"):
		return "firefox"
	case strings.Contains(ua, "Edg/"):
		return "edge"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "Chromium/"), strings.Contains(ua, "CriOS/"):
		return "chrome"
	case strings.Contains(ua, "Safari/") && strings.Contains(ua, "Version/"):
		return "safari"
	case strings.HasPrefix(ua, "Go-http-client"):
		return "go"
	}
	return "other"
}

func listenerOf(r *http.Request) string {
	if addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		return addr.String()
	}
	return ""
}

// cookieInfo reports whether the spike cookie arrived and every cookie *name*
// that did. Cookie values are never recorded.
func (a *app) cookieInfo(r *http.Request) (bool, []string) {
	seen := false
	names := []string{}
	for _, c := range r.Cookies() {
		names = append(names, c.Name)
		if c.Name == a.cookieName {
			seen = true
		}
	}
	sort.Strings(names)
	return seen, names
}

func (a *app) logRequest(r *http.Request, status int) {
	seen, names := a.cookieInfo(r)
	a.requests.write(requestRecord{
		Ms:             time.Now().UnixMilli(),
		Browser:        browserOf(r.UserAgent()),
		Listener:       listenerOf(r),
		Host:           strings.ToLower(r.Host),
		Method:         r.Method,
		Path:           r.URL.RequestURI(),
		Status:         status,
		CookieSeen:     seen,
		CookieNames:    names,
		Origin:         r.Header.Get("Origin"),
		SecFetchSite:   r.Header.Get("Sec-Fetch-Site"),
		SecFetchMode:   r.Header.Get("Sec-Fetch-Mode"),
		SecFetchDest:   r.Header.Get("Sec-Fetch-Dest"),
		ServiceWorker:  r.Header.Get("Service-Worker"),
		ContentLength:  r.ContentLength,
		RequestContent: r.Header.Get("Content-Type"),
	})
}

// record adds one result about the request r.
func (a *app) record(r *http.Request, probe, result string) {
	now := time.Now()
	seen, names := a.cookieInfo(r)
	a.results.add(record{
		Time:         now.Format(time.RFC3339Nano),
		Ms:           now.UnixMilli(),
		Browser:      browserOf(r.UserAgent()),
		Host:         strings.ToLower(r.Host),
		Listener:     listenerOf(r),
		Probe:        probe,
		Result:       result,
		CookieSeen:   seen,
		CookieNames:  names,
		Origin:       r.Header.Get("Origin"),
		SecFetchSite: r.Header.Get("Sec-Fetch-Site"),
		SecFetchMode: r.Header.Get("Sec-Fetch-Mode"),
	})
}

var probeRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)

func cleanProbe(s string) string {
	if probeRE.MatchString(s) {
		return s
	}
	return "unnamed"
}

func cleanResult(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

// ---------------------------------------------------------------- helpers

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", b), nil
}

func (a *app) render(w http.ResponseWriter, name, contentType string, data any) {
	var buf bytes.Buffer
	if err := a.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(buf.Bytes())
}

func (a *app) staticFile(w http.ResponseWriter, name, contentType string) {
	b, err := pagesFS.ReadFile("pages/" + name)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(b)
}

func picPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			img.Set(x, y, color.RGBA{R: 200, G: uint8(30 + 40*y), B: 30, A: 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func methodAllowed(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	for _, m := range allowed {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	w.WriteHeader(http.StatusMethodNotAllowed)
	return false
}

// ---------------------------------------------------------------- app host

type appView struct {
	Port    int
	AURL    string
	BURL    string
	Sandbox string
}

func (a *app) appHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", a.appCSP)
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

const htmlType = "text/html; charset=utf-8"

func (a *app) serveApp(w *statusWriter, r *http.Request) {
	a.appHeaders(w)
	path := r.URL.Path
	q := r.URL.Query()
	if r.Header.Get("Service-Worker") == "script" { // WR17
		a.record(r, "S11-sw-script-request", "Service-Worker: script on the app host -> 403")
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method == http.MethodOptions { // WR5
		if path == "/rpc-test" {
			a.record(r, cleanProbe(q.Get("p")), "OPTIONS (preflight) arrived -> 405")
		}
		w.Header().Set("Allow", "GET, HEAD, POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	switch {
	case path == "/":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		if from := q.Get("from"); from != "" { // S3: a popup from an artifact
			a.record(r, cleanProbe(from), "GET / arrived")
		}
		if seen, _ := a.cookieInfo(r); !seen {
			http.SetCookie(w, &http.Cookie{
				Name: a.cookieName, Value: a.cookieVal, Path: "/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
		}
		a.render(w, "app.html", htmlType, appView{
			Port: a.port, AURL: a.artifactURL(artifacts[0]), BURL: a.artifactURL(artifacts[1]), Sandbox: sandboxFlags,
		})
	case path == "/s14":
		if methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			a.render(w, "s14.html", htmlType, nil)
		}
	case path == "/app.js" || path == "/s14.js":
		if methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			a.staticFile(w, path[1:], "text/javascript; charset=utf-8")
		}
	case path == "/app.css":
		if methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			a.staticFile(w, "app.css", "text/css; charset=utf-8")
		}
	case path == "/results":
		if methodAllowed(w, r, http.MethodGet) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(a.results.snapshot())
		}
	case path == "/seen":
		a.serveSeen(w, r)
	case strings.HasPrefix(path, "/report/"):
		a.serveReport(w, r)
	case path == "/rpc-test":
		if !methodAllowed(w, r, http.MethodPost) {
			a.record(r, cleanProbe(q.Get("p")), r.Method+" arrived -> 405")
			return
		}
		n := a.sse.Load()
		a.record(r, cleanProbe(q.Get("p")), fmt.Sprintf("POST arrived (open event streams: %d)", n))
		seen, _ := a.cookieInfo(r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"cookieSeen":%t}`, seen)
	case path == "/events":
		a.serveEvents(w, r)
	case path == "/popup-target" || path == "/nav-test" || path == "/navigated-by-artifact":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		probe := cleanProbe(q.Get("p"))
		if path == "/navigated-by-artifact" {
			probe = "S2-top-navigated"
		}
		a.record(r, probe, "GET "+path+" arrived")
		w.Header().Set("Content-Type", htmlType)
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>spike</title><p>recorded %s (%s). Close this tab or go back.</p>", path, probe)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (a *app) serveSeen(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `{"seen":%t}`, a.results.seen(r.URL.Query().Get("probe"), since))
}

// serveReport handles /report/<probe>/<result>, on whichever host the probe runs.
func (a *app) serveReport(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	probe, result, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/report/"), "/")
	if !probeRE.MatchString(probe) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	a.record(r, probe, cleanResult(result))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// serveEvents is the SSE stream of S7 and S14. It stays open until the client leaves.
func (a *app) serveEvents(w *statusWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	n := a.sse.Add(1)
	defer a.sse.Add(-1)
	a.record(r, cleanProbe(r.URL.Query().Get("p")), fmt.Sprintf("GET /events arrived (open event streams: %d)", n))
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	fmt.Fprintf(w, "retry: 3000\nevent: hello\ndata: {\"open\":%d}\n\n", n)
	w.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.done:
			return
		case <-tick.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			w.Flush()
		}
	}
}

// ---------------------------------------------------------------- artifact host

type artifactView struct {
	Name, Label, ID string
	AppOrigin       string
	OtherBase       string
	OtherLabel      string
	Red             int
}

func (a *app) serveArtifact(w *statusWriter, r *http.Request, label string) {
	h := w.Header()
	h.Set("Content-Security-Policy", a.artCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	path := r.URL.Path

	if r.Header.Get("Service-Worker") == "script" { // WR17, and S11's observation
		a.record(r, "S11-sw-script-request", "Service-Worker: script sent for "+path+" -> 403")
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	switch {
	case strings.HasPrefix(path, "/report/"):
		a.serveReport(w, r)
		return
	case path == "/seen":
		a.serveSeen(w, r)
		return
	}
	// WR7: /a/<id>/<file> where the id belongs to this host's label (R1).
	rest, ok := strings.CutPrefix(path, "/a/")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	id, file, ok := strings.Cut(rest, "/")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var self, other artifact
	found := false
	for i, art := range artifacts {
		if art.ID == id && art.Label == label {
			self, other, found = art, artifacts[1-i], true
		}
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	view := artifactView{
		Name: self.Name, Label: self.Label, ID: self.ID, Red: self.Red,
		AppOrigin:  "http://" + a.appHost,
		OtherBase:  a.artifactURL(other),
		OtherLabel: other.Label,
	}
	switch file {
	case "":
		a.render(w, "artifact.html", htmlType, view)
	case "probe.js":
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		a.staticFile(w, "probe.js", "text/javascript; charset=utf-8")
	case "script.js":
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		a.render(w, "script.js", "text/javascript; charset=utf-8", view)
	case "style.css":
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		a.render(w, "style.css", "text/css; charset=utf-8", view)
	case "sw.js":
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		fmt.Fprint(w, "// spike service worker (never served to a Service-Worker: script request)\n")
	case "pic.png": // the one file without CORP: images stay embeddable
		w.Header().Set("Content-Type", "image/png")
		w.Write(picPNG())
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// ---------------------------------------------------------------- running

type running struct {
	app  *app
	srv  *http.Server
	lns  []net.Listener
	port int
	dir  string
	wg   sync.WaitGroup
}

func mustBeLoopback(l net.Listener) error {
	if ta, ok := l.Addr().(*net.TCPAddr); !ok || !ta.IP.IsLoopback() {
		return fmt.Errorf("refusing to serve on a non-loopback address %s", l.Addr())
	}
	return nil
}

// start listens on 127.0.0.1:port (and [::1]:port with v6) and serves.
func start(port int, v6 bool, dir string) (*running, error) {
	l4, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	bound := l4.Addr().(*net.TCPAddr).Port
	lns := []net.Listener{l4}
	if v6 {
		l6, err := net.Listen("tcp6", "[::1]:"+strconv.Itoa(bound))
		if err != nil {
			l4.Close()
			return nil, fmt.Errorf("-v6: %w", err)
		}
		lns = append(lns, l6)
	}
	for _, l := range lns {
		if err := mustBeLoopback(l); err != nil {
			return nil, err
		}
	}
	a, err := newApp(bound, dir)
	if err != nil {
		return nil, err
	}
	run := &running{
		app: a, lns: lns, port: bound, dir: dir,
		srv: &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 64 << 10},
	}
	for _, l := range lns {
		run.wg.Add(1)
		go func() {
			defer run.wg.Done()
			if err := run.srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintln(os.Stderr, "spike: serve:", err)
			}
		}()
	}
	return run, nil
}

func (r *running) stop() {
	r.app.close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r.srv.Shutdown(ctx)
	r.wg.Wait()
}

func main() {
	port := flag.Int("port", 0, "port on 127.0.0.1 (0 = a free one)")
	v6 := flag.Bool("v6", false, "also listen on [::1]:port")
	self := flag.Bool("selfcheck", false, "check routing and headers with Go's client, then exit")
	flag.Parse()
	if err := runMain(*port, *v6, *self); err != nil {
		fmt.Fprintln(os.Stderr, "spike:", err)
		os.Exit(1)
	}
}

func runMain(port int, v6, selfcheck bool) error {
	dir, err := os.MkdirTemp("", "ccweb-spike-")
	if err != nil {
		return err
	}
	if selfcheck {
		defer os.RemoveAll(dir)
		return runSelfcheck(dir, os.Stdout)
	}
	run, err := start(port, v6, dir)
	if err != nil {
		return err
	}
	a := run.app
	fmt.Printf("spike: app page   http://%s/\n", a.appHost)
	fmt.Printf("spike: artifact A %s\n", a.artifactURL(artifacts[0]))
	fmt.Printf("spike: artifact B %s\n", a.artifactURL(artifacts[1]))
	for _, l := range run.lns {
		fmt.Printf("spike: listening on %s\n", l.Addr())
	}
	fmt.Printf("spike: results    %s/results.jsonl\n", dir)
	fmt.Printf("spike: requests   %s/requests.jsonl\n", dir)
	fmt.Println("spike: Ctrl+C stops the server; the files stay.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	run.stop()
	return nil
}
