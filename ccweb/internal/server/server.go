package server

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"devtools/core/artifactfs"

	"ccweb/internal/rpc"
)

// Config is what the server needs; the caller has prepared all of it.
type Config struct {
	// Port is the port of the listener: Host headers and the CSP name it.
	Port    int
	Secrets Secrets
	// Dist is the frontend bundle: index.html, main.js, main.css, ...
	Dist fs.FS
	RPC  *rpc.Dispatcher
	Hub  *Hub
	// ArtifactSource is what the artifact hosts serve from; it reports false
	// until startup is done. Nil: the artifact hosts have nothing.
	ArtifactSource func() (artifactfs.Source, bool)
	// Uploads takes POST /upload. Nil: there is no upload.
	Uploads *Uploads
	// OpenArtifact finds where /open/artifact/{id}?file= goes (see
	// openartifact.go). Nil: there is no such route.
	OpenArtifact OpenArtifactFunc
	// Wrap, when set, puts a handler around the whole server: it sees every
	// request before the host is classified. Only the probe build sets it (the
	// recorder of W8); the release build never does, and the nolisten-style test
	// keeps the recorder's package out of it.
	Wrap func(http.Handler) http.Handler
}

// Server is the HTTP surface of the app (docs/ccweb/01-architecture.md
// section 4).
type Server struct {
	cfg  Config
	http *http.Server
	// artifacts is core's handler of the artifact hosts.
	artifacts http.Handler
}

// New returns a server that is not listening yet.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg}
	if cfg.ArtifactSource != nil {
		s.artifacts = artifactfs.Handler(cfg.ArtifactSource)
	}
	var handler http.Handler = s
	if cfg.Wrap != nil {
		handler = cfg.Wrap(s)
	}
	s.http = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// A kept-alive connection that sends nothing is closed after a minute (it
		// only counts between requests: an event stream or a running upload is
		// not idle). There is no ReadTimeout: it bounds the whole request, body
		// included, so it would cut off a 200 MiB upload from a slow browser, and
		// one value fits neither /rpc nor /upload. A stalled upload only holds
		// one of the four upload places, until uploadTTL removes its directory.
		IdleTimeout:    time.Minute,
		MaxHeaderBytes: 64 << 10,
		ErrorLog:       log.Default(),
	}
	if cfg.Hub != nil {
		// Streams never end by themselves, and Shutdown waits for them.
		s.http.RegisterOnShutdown(cfg.Hub.Close)
	}
	return s
}

// Serve serves on ln until Shutdown. It refuses a listener that is not on the
// loopback interface or not on the configured port (WR1).
func (s *Server) Serve(ln net.Listener) error {
	if err := CheckLoopback(ln.Addr()); err != nil {
		ln.Close()
		return err
	}
	if port, err := Port(ln); err != nil || port != s.cfg.Port {
		ln.Close()
		return fmt.Errorf("the listener is on port %d, the server is configured for %d", port, s.cfg.Port)
	}
	return s.http.Serve(ln)
}

// Shutdown stops accepting, ends the event streams and waits for the calls
// that are running, until ctx is done.
func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }

// ErrServerClosed is what Serve returns after Shutdown.
var ErrServerClosed = http.ErrServerClosed

// Handler is the handler of the server, for tests that do not listen.
func (s *Server) Handler() http.Handler { return s }

// ServeHTTP classifies the host first (WR2): nothing else runs for a request
// that is for neither the app nor an artifact.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch classifyHost(r, s.cfg.Port) {
	case hostApp:
		s.serveApp(w, r)
	case hostArtifact:
		s.serveArtifactHost(w, r)
	default:
		w.WriteHeader(http.StatusMisdirectedRequest)
	}
}

// serviceWorkerScript reports whether the request fetches a service worker's
// script (WR17).
func serviceWorkerScript(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Service-Worker")), "script")
}

// serveApp routes a request for 127.0.0.1:P.
func (s *Server) serveApp(w http.ResponseWriter, r *http.Request) {
	setAppHeaders(w.Header(), s.cfg.Port)
	if serviceWorkerScript(r) {
		refuse(w, http.StatusForbidden, false, "service workers are not allowed")
		return
	}
	// OPTIONS, PUT, DELETE and the rest: no CORS, nothing to do (WR5).
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		refuse(w, http.StatusMethodNotAllowed, false, "method not allowed")
		return
	}
	p := r.URL.Path
	switch {
	case p == "/auth":
		s.handleAuth(w, r)
	case strings.HasPrefix(p, "/rpc/"):
		s.handleRPC(w, r)
	case p == "/events":
		if s.check(w, r, route{method: http.MethodGet, api: true, site: siteSameOrNone}) {
			if s.cfg.Hub == nil {
				http.NotFound(w, r)
				return
			}
			s.cfg.Hub.serve(w, r)
		}
	case p == "/upload":
		s.handleUpload(w, r)
	case p == "/open" || strings.HasPrefix(p, "/open/"):
		s.handleOpen(w, r)
	default:
		if s.check(w, r, route{method: http.MethodGet, site: siteAny}) {
			s.handleStatic(w, r)
		}
	}
}

// handleRPC is POST /rpc/{Service}/{Method}.
func (s *Server) handleRPC(w http.ResponseWriter, r *http.Request) {
	rt := route{method: http.MethodPost, api: true, site: siteSameOrigin, contentType: "application/json"}
	if !s.check(w, r, rt) {
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/rpc/"), "/")
	if s.cfg.RPC == nil || len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		noStore(w.Header())
		rpc.WriteError(w, http.StatusNotFound, "unknown method")
		return
	}
	s.cfg.RPC.Handle(w, r, parts[0], parts[1])
}
