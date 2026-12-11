package app

// What the app's own windows may do (docs/plan/04-security.md R3). MyGo trusts
// a top-level page of any custom scheme, file: and about:, so an app window
// must never show anything but the app's own pages.

import "net/url"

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
