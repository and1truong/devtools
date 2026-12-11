package server

import (
	"net/http"
	"strconv"
	"strings"

	"ccweb/internal/artifacthost"
)

// hostKind is what the Host header of a request names (WR2).
type hostKind int

const (
	hostUnknown hostKind = iota
	hostApp
	hostArtifact
)

// classifyHost decides what a request is for, before anything else looks at
// it: exactly 127.0.0.1:P is the app, an artifact host (internal/artifacthost) on port P, and
// everything else, DNS rebinding included, nothing. The comparison is on the
// whole lower-cased string, so that a trailing dot, a missing or other port,
// brackets or spaces cannot pass.
func classifyHost(r *http.Request, port int) hostKind {
	name, ok := hostName(r, port)
	if !ok {
		return hostUnknown
	}
	if name == Host {
		return hostApp
	}
	if _, ok := artifacthost.Label(name); ok {
		return hostArtifact
	}
	return hostUnknown
}

// hostName is the lower-cased host name of the request without its port, which
// must be port. Anything else is not a name this server answers to.
func hostName(r *http.Request, port int) (string, bool) {
	// An absolute-form request (or "*", or an authority) names its host in the
	// request line, and net/http then overwrites r.Host with it and drops the
	// Host header, so a mismatch can no longer be seen. Browsers never send
	// one to a server: refuse every request whose target is not a path.
	if r.RequestURI != "" && !strings.HasPrefix(r.RequestURI, "/") {
		return "", false
	}
	return strings.CutSuffix(strings.ToLower(r.Host), ":"+strconv.Itoa(port))
}
