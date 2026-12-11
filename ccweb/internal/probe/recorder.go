//go:build probe

package probe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ccweb/internal/artifacthost"
)

// Recorder writes the two logs and answers the probes of the hostile pages.
type Recorder struct {
	port    int
	appHost string
	out     io.Writer
	now     func() time.Time

	mu      sync.Mutex
	probes  *os.File
	denials *os.File
	targets Targets
}

// New opens the logs in dir (appending: a second run of a sandbox adds to
// them), 0600, and writes the start line. out gets one line when a page says it
// is done; it may be nil.
func New(dir string, port int, out io.Writer, now func() time.Time) (*Recorder, error) {
	if now == nil {
		now = time.Now
	}
	if out == nil {
		out = io.Discard
	}
	r := &Recorder{port: port, appHost: "127.0.0.1:" + strconv.Itoa(port), out: out, now: now}
	open := func(name string) (*os.File, error) {
		return os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	}
	var err error
	if r.probes, err = open(ProbesLog); err != nil {
		return nil, err
	}
	if r.denials, err = open(DenialsLog); err != nil {
		r.probes.Close()
		return nil, err
	}
	r.targets.AppOrigin = "http://" + r.appHost
	r.write(r.probes, Event{Kind: KindStart, AppOrigin: r.targets.AppOrigin})
	return r, nil
}

// SetTargets says which artifacts the seed made.
func (r *Recorder) SetTargets(t Targets) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.AppOrigin = r.targets.AppOrigin
	r.targets = t
}

// Close closes the logs.
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	err := r.probes.Close()
	if derr := r.denials.Close(); err == nil {
		err = derr
	}
	return err
}

func (r *Recorder) write(f *os.File, e Event) {
	e.Time = r.now().UTC().Format("2006-01-02T15:04:05.000000000Z")
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	f.Write(append(line, '\n'))
}

// BrowserOf names the browser of a User-Agent.
func BrowserOf(ua string) string {
	switch {
	case strings.Contains(ua, "Firefox/") || strings.Contains(ua, "FxiOS/"):
		return "Firefox"
	case strings.Contains(ua, "Edg/") || strings.Contains(ua, "EdgA/"):
		return "Edge"
	case strings.Contains(ua, "Chrome/") || strings.Contains(ua, "CriOS/"):
		return "Chrome"
	case strings.Contains(ua, "Safari/") && strings.Contains(ua, "Version/"):
		return "Safari"
	}
	return "other"
}

// Wrap is the handler to give server.Config.Wrap: it answers __probe requests
// of the artifact hosts and records the rest.
func (r *Recorder) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r.answerProbe(w, req) {
			return
		}
		c := &capture{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(c, req)
		r.record(req, c)
	})
}

// hostOf names the host of a request: "app", "artifact" (with its label) or "".
func (r *Recorder) hostOf(req *http.Request) (kind, label string) {
	host := strings.ToLower(req.Host)
	if host == r.appHost {
		return "app", ""
	}
	name, ok := strings.CutSuffix(host, ":"+strconv.Itoa(r.port))
	if !ok {
		return "", ""
	}
	if l, ok := artifacthost.Label(name); ok {
		return "artifact", l
	}
	return "", ""
}

const probePrefix = "__probe/"

// answerProbe handles GET /a/<id>/__probe/config and /a/<id>/__probe/<name>/<result>
// on an artifact host. It reports whether the request was one.
func (r *Recorder) answerProbe(w http.ResponseWriter, req *http.Request) bool {
	kind, _ := r.hostOf(req)
	if kind != "artifact" {
		return false
	}
	rest, ok := strings.CutPrefix(req.URL.Path, "/a/")
	if !ok {
		return false
	}
	id, rest, ok := strings.Cut(rest, "/")
	if !ok || !strings.HasPrefix(rest, probePrefix) {
		return false
	}
	rest = strings.TrimPrefix(rest, probePrefix)
	if req.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return true
	}
	w.Header().Set("Cache-Control", "no-store")
	r.mu.Lock()
	targets := r.targets
	r.mu.Unlock()
	self, class := Target{ID: id}, ""
	for _, t := range []Target{targets.HTML, targets.TSX, targets.Notes} {
		if t.ID == id {
			self, class = t, t.Class
		}
	}
	if rest == "config" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Config{AppOrigin: targets.AppOrigin, Self: self, Other: targets.Notes})
		return true
	}
	name, result, ok := strings.Cut(rest, "/")
	if !ok {
		http.NotFound(w, req)
		return true
	}
	// URL.Path is decoded once; the page encoded each part with
	// encodeURIComponent, so a "/" in a result arrives as %2F in RawPath only.
	// Cut on the raw form.
	if raw := req.URL.EscapedPath(); raw != "" {
		if _, rawRest, ok := strings.Cut(raw, "/"+probePrefix); ok {
			if n, res, ok := strings.Cut(rawRest, "/"); ok {
				name, result = n, res
			}
		}
	}
	name, _ = url.PathUnescape(name)
	result, _ = url.PathUnescape(result)
	if len(result) > 2000 {
		result = result[:2000]
	}
	e := Event{
		Kind: KindProbe, Browser: BrowserOf(req.UserAgent()), Host: strings.ToLower(req.Host),
		Artifact: id, Class: class, Name: name, Result: result,
	}
	r.write(r.probes, e)
	if name == "done" {
		fmt.Fprintf(r.out, "probe: %s: the %s artifact is done\n", e.Browser, orUnknown(class))
	}
	w.WriteHeader(http.StatusNoContent)
	return true
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// record logs a request that went through the server.
func (r *Recorder) record(req *http.Request, c *capture) {
	kind, _ := r.hostOf(req)
	path := req.URL.Path
	if path == "/favicon.ico" {
		return
	}
	e := Event{
		Browser: BrowserOf(req.UserAgent()), Host: strings.ToLower(req.Host), Method: req.Method, Path: path,
		Status: c.status, Origin: req.Header.Get("Origin"), Site: req.Header.Get("Sec-Fetch-Site"),
		Dest: req.Header.Get("Sec-Fetch-Dest"), Tag: req.URL.Query().Get("pw"),
	}
	if _, err := req.Cookie("ccweb_" + strconv.Itoa(r.port)); err == nil {
		e.Cookie = true
	}
	h := c.Header()
	e.NoFrame = h.Get("X-Frame-Options") == "DENY" && strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'")

	refused := c.status >= 400
	if kind == "app" && strings.HasPrefix(path, "/rpc/") && req.Method == http.MethodPost {
		// A call ran when the dispatcher took it: its own refusals are not calls.
		switch c.status {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed,
			http.StatusUnsupportedMediaType, http.StatusMisdirectedRequest:
			refused = true
		default:
			refused = false
		}
	}
	if refused {
		e.Kind, e.Reason = KindDenied, c.reason()
		r.write(r.denials, e)
		return
	}
	// Only what the app does for its page: calls, streams, uploads, tabs.
	call := kind == "app" && (strings.HasPrefix(path, "/rpc/") || path == "/events" || path == "/upload" || strings.HasPrefix(path, "/open/"))
	if call || e.Tag != "" {
		e.Kind = KindRequest
		r.write(r.probes, e)
	}
}

// capture keeps the status of an answer and the start of a refusal's text.
type capture struct {
	http.ResponseWriter
	status int
	wrote  bool
	body   bytes.Buffer
}

func (c *capture) WriteHeader(status int) {
	if !c.wrote {
		c.status, c.wrote = status, true
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.wrote {
		c.wrote = true
	}
	if c.status >= 400 && c.body.Len() < 200 {
		c.body.Write(p[:min(len(p), 200-c.body.Len())])
	}
	return c.ResponseWriter.Write(p)
}

// Flush keeps event streams streaming.
func (c *capture) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (c *capture) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// reason is the start of the body of a refusal as one line of text.
func (c *capture) reason() string {
	text := strings.Join(strings.Fields(c.body.String()), " ")
	if text == "" {
		return http.StatusText(c.status)
	}
	return text
}
