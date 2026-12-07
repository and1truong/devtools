package app

// What the app's own windows may do (docs/plan/04-security.md R3). MyGo trusts
// a top-level page of any custom scheme, file: and about:, so an app window
// must never show anything but the app's own pages.

import (
	"errors"
	"net/url"
	"strings"
)

// maxRoute is far longer than any route of the app.
const maxRoute = 4096

// AllowNavigation reports whether the main frame of an app window may go to
// rawURL: only to a page of the frontend.
func AllowNavigation(goos, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil || u.Opaque != "" {
		return false
	}
	origin := u.Scheme + "://" + u.Host
	// MyGo reports the pages of a scheme by its own URL on Windows too.
	return origin == FrontendOrigin("") || origin == FrontendOrigin(goos)
}

// ExternalURL reports whether rawURL may be handed to the system, to open in
// the browser or the mail program.
func ExternalURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	switch u.Scheme { // url.Parse lowercases it
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != ""
	}
	return false
}

// CheckRoute accepts a path of the app's own pages, with its query. A window is
// loaded at it without the navigation policy being asked, so anything that
// could name another origin is refused.
func CheckRoute(route string) error {
	bad := errors.New("bad route")
	if len(route) > maxRoute || !strings.HasPrefix(route, "/") || strings.HasPrefix(route, "//") {
		return bad
	}
	// Browsers read a backslash as a slash and drop some control characters.
	if strings.ContainsFunc(route, func(r rune) bool { return r <= ' ' || r == '\\' || r == 0x7f }) {
		return bad
	}
	u, err := url.Parse(route)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return bad
	}
	return nil
}
