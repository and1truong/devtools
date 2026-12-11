//go:build probe

// Package probe is the recorder of the browser probes (docs/ccweb/02-security.md
// section 4.2, slice W8). It exists only in a build with the tag probe: the
// release build has no copy of it (TestReleaseBuildHasNoProbe).
//
// What a run leaves behind, in the data directory of the sandbox:
//
//	probes.log   one JSON line per probe result the hostile pages report, per
//	             request that was answered as a call (an RPC that ran, an event
//	             stream, an upload, a tab), and per request that carries a probe
//	             tag (?pw=PW7)
//	denials.log  one JSON line per request that was refused, with the reason
//
// Neither log holds a token, a cookie value or a query string: only whether the
// cookie was present, and the tag of a probe.
package probe

// Log file names, in the data directory.
const (
	ProbesLog  = "probes.log"
	DenialsLog = "denials.log"
)

// Kinds of Event.
const (
	// KindStart is the first line of probes.log: the origin of the app.
	KindStart = "start"
	// KindProbe is a result a hostile page reported.
	KindProbe = "probe"
	// KindRequest is a request that was answered, not refused.
	KindRequest = "request"
	// KindDenied is a request that was refused.
	KindDenied = "denied"
)

// Event is one line of either log.
type Event struct {
	// Time is UTC, RFC 3339 with nanoseconds: it sorts as text.
	Time string `json:"t"`
	Kind string `json:"kind"`
	// Browser is read from User-Agent: Safari, Chrome, Firefox, Edge or other.
	Browser string `json:"browser,omitempty"`
	// Host is the Host header, lower case.
	Host string `json:"host,omitempty"`

	// KindStart.
	AppOrigin string `json:"appOrigin,omitempty"`

	// KindProbe: the page that reported, which probe and what it saw.
	Artifact string `json:"artifact,omitempty"`
	// Class is html, tsx or notes: what the artifact is in the seed.
	Class  string `json:"class,omitempty"`
	Name   string `json:"name,omitempty"`
	Result string `json:"result,omitempty"`

	// KindRequest and KindDenied.
	Method string `json:"method,omitempty"`
	// Path is the path of the request, never its query.
	Path   string `json:"path,omitempty"`
	Status int    `json:"status,omitempty"`
	// Reason is the start of the answer's body, for a denial.
	Reason string `json:"reason,omitempty"`
	Origin string `json:"origin,omitempty"`
	// Site and Dest are Sec-Fetch-Site and Sec-Fetch-Dest.
	Site string `json:"site,omitempty"`
	Dest string `json:"dest,omitempty"`
	// Cookie is whether the app's cookie came with the request.
	Cookie bool `json:"cookie,omitempty"`
	// Tag is the value of the pw query parameter: which probe sent the request.
	Tag string `json:"tag,omitempty"`
	// NoFrame is whether the answer forbids being framed: X-Frame-Options DENY
	// and frame-ancestors 'none'.
	NoFrame bool `json:"noFrame,omitempty"`
}

// Target is an artifact of the seed.
type Target struct {
	ID     string `json:"id"`
	Class  string `json:"class"`
	Origin string `json:"origin"`
	URL    string `json:"url"`
}

// Targets are the three artifacts of the seed.
type Targets struct {
	AppOrigin string `json:"appOrigin"`
	HTML      Target `json:"html"`
	TSX       Target `json:"tsx"`
	// Notes is the artifact B of the probes: the one the hostile ones must not
	// read from.
	Notes Target `json:"notes"`
}

// Config is what a hostile page asks for at __probe/config.
type Config struct {
	AppOrigin string `json:"appOrigin"`
	Self      Target `json:"self"`
	Other     Target `json:"other"`
}
