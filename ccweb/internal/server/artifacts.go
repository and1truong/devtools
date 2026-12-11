package server

import (
	"net/http"

	"ccweb/internal/artifacthost"
)

// serveArtifactHost is the host of an artifact's own origin (WR7). The files
// come from core/artifactfs.Handler, unchanged; this adapter is what is
// ccweb's: the method rule, the header that says who may frame the page, no
// cookie going in (the handler sets none), and the host in the form the handler
// compares. Nothing of the app is reachable here: any other path is the handler's 404
// (WR8 barrier a).
func (s *Server) serveArtifactHost(w http.ResponseWriter, r *http.Request) {
	if serviceWorkerScript(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	// Only the app and the artifact itself may frame it.
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self' "+s.origin())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name, _ := hostName(r, s.cfg.Port)
	label, ok := artifacthost.Label(name)
	if s.artifacts == nil || !ok {
		http.NotFound(w, r)
		return
	}
	// A copy: the handler reads the label from URL.Host (as it did on the
	// scheme), and no cookie of the browser is ever looked at on this host.
	artifact := r.Clone(r.Context())
	artifact.Header.Del("Cookie")
	artifact.URL.Host = label
	s.artifacts.ServeHTTP(w, artifact)
}
