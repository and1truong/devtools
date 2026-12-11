package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// hostKind is what the Host header of a request names (WR2).
type hostKind int

const (
	hostUnknown hostKind = iota
	hostApp
	hostArtifact
)

// artifactLabel is the host of an artifact's own origin, without the port.
var artifactLabel = regexp.MustCompile(`^h[0-9a-f]{16}\.localhost$`)

// classifyHost decides what a request is for, before anything else looks at
// it: exactly 127.0.0.1:P is the app, h<16 hex>.localhost:P an artifact, and
// everything else, DNS rebinding included, nothing. The comparison is on the
// whole lower-cased string, so that a trailing dot, a missing or other port,
// brackets or spaces cannot pass.
func classifyHost(r *http.Request, port int) hostKind {
	// An absolute-form request (or "*", or an authority) names its host in the
	// request line, and net/http then overwrites r.Host with it and drops the
	// Host header, so a mismatch can no longer be seen. Browsers never send
	// one to a server: refuse every request whose target is not a path.
	if r.RequestURI != "" && !strings.HasPrefix(r.RequestURI, "/") {
		return hostUnknown
	}
	host := strings.ToLower(r.Host)
	suffix := ":" + strconv.Itoa(port)
	name, ok := strings.CutSuffix(host, suffix)
	if !ok {
		return hostUnknown
	}
	switch {
	case name == Host:
		return hostApp
	case artifactLabel.MatchString(name):
		return hostArtifact
	}
	return hostUnknown
}
