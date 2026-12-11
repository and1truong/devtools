// Package artifacthost is the one place that knows how an artifact's own origin
// is spelled in a browser: h<16 hex>.localhost:PORT, one host name per artifact
// under .localhost, on the port of the app (docs/ccweb/02-security.md WR2, WR7).
//
// Whether browsers resolve *.localhost to the loopback, keep two such hosts
// apart as origins, and enforce CORP and frame-src between them is what W0's
// browser spike decides (docs/ccweb/05-spike-results.md), and its results are
// not in yet. Every other file asks this package for a host, an origin, a URL or
// a CSP source and parses a Host header with it, so that if the scheme must
// change (for instance to one loopback port per artifact) this package and the
// regular expression in frontend/src/frames.ts are what change.
package artifacthost

import (
	"regexp"
	"strconv"
	"strings"
)

// domain is what follows the label of an artifact's host.
const domain = ".localhost"

// label is the form of devtools/core/artifactfs's OriginKey.Host.
var label = regexp.MustCompile(`^h[0-9a-f]{16}$`)

// Label returns the label of an artifact's host, "h" and 16 hex digits, when
// name is such a host without its port: the lower-cased host name of a request.
func Label(name string) (string, bool) {
	l, ok := strings.CutSuffix(name, domain)
	if !ok || !label.MatchString(l) {
		return "", false
	}
	return l, true
}

// Host is the Host header a browser sends for the artifact with this label.
func Host(l string, port int) string { return l + domain + ":" + strconv.Itoa(port) }

// Origin is the origin of the artifact with this label.
func Origin(l string, port int) string { return "http://" + Host(l, port) }

// URL is the address of the page of an artifact: the root of its folder.
func URL(l string, port int, id string) string { return Origin(l, port) + "/a/" + id + "/" }

// FrameSource is the CSP source that matches every artifact origin of the app.
func FrameSource(port int) string { return "http://*" + domain + ":" + strconv.Itoa(port) }
