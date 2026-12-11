package server

import (
	"mime"
	"net/http"
	"strconv"
)

// fetchSite is what a route accepts in Sec-Fetch-Site when the browser sends
// it (WR4).
type fetchSite int

const (
	// siteSameOrigin is for requests that change something.
	siteSameOrigin fetchSite = iota
	// siteSameOrNone also accepts a navigation the user typed or opened.
	siteSameOrNone
	// siteAny is for the static files and /auth.
	siteAny
)

// route says what a request to a path of the app host must be.
type route struct {
	method string // POST, or GET (which allows HEAD)
	// api: a refusal is JSON, as a script is the caller.
	api bool
	// site is what Sec-Fetch-Site may say.
	site fetchSite
	// contentType is the media type a POST must have.
	contentType string
	// public routes need no cookie (/auth only).
	public bool
}

// check applies WR4 and WR3, in that order, and replies when it refuses. Methods
// other than GET, HEAD and POST were refused before.
func (s *Server) check(w http.ResponseWriter, r *http.Request, rt route) bool {
	switch rt.method {
	case http.MethodPost:
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			refuse(w, http.StatusMethodNotAllowed, rt.api, "method not allowed")
			return false
		}
		// Not a CORS check: the browser sends the page's own origin with
		// every POST, and nothing but the app's page has it.
		if r.Header.Get("Origin") != s.origin() {
			refuse(w, http.StatusForbidden, rt.api, "bad origin")
			return false
		}
	default:
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			refuse(w, http.StatusMethodNotAllowed, rt.api, "method not allowed")
			return false
		}
	}
	if !siteAllowed(r.Header.Get("Sec-Fetch-Site"), rt.site) {
		refuse(w, http.StatusForbidden, rt.api, "bad request site")
		return false
	}
	if rt.contentType != "" && !hasMediaType(r, rt.contentType) {
		refuse(w, http.StatusUnsupportedMediaType, rt.api, "unsupported content type")
		return false
	}
	if !rt.public && !s.authenticated(r) {
		unauthorized(w, rt.api)
		return false
	}
	return true
}

// origin is the origin of the app's pages.
func (s *Server) origin() string { return "http://" + Host + ":" + strconv.Itoa(s.cfg.Port) }

// siteAllowed applies a Sec-Fetch-Site policy; a browser that does not send
// the header passes (the Origin check and the cookie still apply).
func siteAllowed(value string, site fetchSite) bool {
	if value == "" || site == siteAny {
		return true
	}
	if value == "same-origin" {
		return true
	}
	return value == "none" && site == siteSameOrNone
}

// hasMediaType reports whether Content-Type is that media type, whatever its
// parameters.
func hasMediaType(r *http.Request, want string) bool {
	got, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	// A parameter that does not parse leaves the media type itself readable.
	if err != nil && got == "" {
		return false
	}
	return got == want
}
