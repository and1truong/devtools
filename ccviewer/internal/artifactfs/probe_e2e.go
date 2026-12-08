//go:build e2e

package artifactfs

// Test builds only (docs/plan/04-security.md section 4). A hostile page reports
// what a probe saw by requesting /a/<id>/__probe/<name>/<result>, recorded in
// $CCV_DATA_DIR/probes.log. Every other request is recorded in requests.log
// with its answer, which shows that a probe's request did reach the handler.

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func init() { wrap = recorded }

// Probe is a line of probes.log.
type Probe struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Result string `json:"result"`
}

// Request is a line of requests.log.
type Request struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Status int    `json:"status"`
}

var logMu sync.Mutex

func record(file string, line any) {
	dir := os.Getenv("CCV_DATA_DIR")
	data, err := json.Marshal(line)
	if dir == "" || err != nil {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		log.Printf("e2e: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		log.Printf("e2e: %v", err)
	}
}

// probeOf reads a probe report from a URL.
func probeOf(u *url.URL) (Probe, bool) {
	// The escaped path: a result may hold an encoded slash.
	parts := strings.Split(u.EscapedPath(), "/")
	if len(parts) != 6 || parts[1] != "a" || parts[3] != "__probe" {
		return Probe{}, false
	}
	name, err1 := url.PathUnescape(parts[4])
	result, err2 := url.PathUnescape(parts[5])
	return Probe{ID: parts[2], Name: name, Result: result}, err1 == nil && err2 == nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func recorded(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := probeOf(r.URL); ok && r.Method == http.MethodGet && r.URL.Host == Host(p.ID) {
			record("probes.log", p)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		h.ServeHTTP(sw, r)
		record("requests.log", Request{Method: r.Method, URL: r.URL.String(), Status: sw.status})
	})
}
