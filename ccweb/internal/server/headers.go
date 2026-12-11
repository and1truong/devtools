package server

import (
	"fmt"
	"net/http"

	"ccweb/internal/artifacthost"
)

// cspFormat is the Content-Security-Policy of every app-host response (WR6).
// Its one verb is the source that matches the artifact origins of the app.
const cspFormat = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: %[1]s; " +
	"frame-src %[1]s blob: data:; " +
	"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// CSP returns the policy for the port.
func CSP(port int) string { return fmt.Sprintf(cspFormat, artifacthost.FrameSource(port)) }

// setAppHeaders sets what every app-host response carries (WR6). No
// Access-Control-* header is ever set (WR5).
func setAppHeaders(h http.Header, port int) {
	h.Set("Content-Security-Policy", CSP(port))
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// noStore marks a reply that must not be kept.
func noStore(h http.Header) { h.Set("Cache-Control", "no-store") }
