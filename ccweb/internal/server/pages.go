package server

import (
	"net/http"

	"devtools/core/redact"

	"ccweb/internal/rpc"
)

// NotSignedIn is the text of the 401 page and of the error of an RPC that is
// refused for lack of the cookie; the frontend shows it as it is.
const NotSignedIn = "This ccweb session is not signed in. Run `ccweb open` in a terminal."

// badLink is the text of the page for a wrong token.
const badLink = "This sign-in link is not valid. Run `ccweb open` in a terminal."

// page is a static page: no script, nothing from the request in it.
func page(text string) []byte {
	return []byte("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>CC Viewer</title></head>\n" +
		"<body><p>" + htmlText(text) + "</p></body></html>\n")
}

// htmlText escapes the little a fixed text can hold, and shows `x` as code.
func htmlText(s string) string {
	var out []byte
	code := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '`':
			if code {
				out = append(out, "</code>"...)
			} else {
				out = append(out, "<code>"...)
			}
			code = !code
		case '<':
			out = append(out, "&lt;"...)
		case '>':
			out = append(out, "&gt;"...)
		case '&':
			out = append(out, "&amp;"...)
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// writePage replies with a no-store page.
func writePage(w http.ResponseWriter, status int, text string) {
	noStore(w.Header())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(page(text))
}

// unauthorized answers a request without the cookie: JSON for the endpoints a
// script calls, the page for a navigation.
func unauthorized(w http.ResponseWriter, api bool) {
	if api {
		noStore(w.Header())
		rpc.WriteError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	writePage(w, http.StatusUnauthorized, NotSignedIn)
}

// refuse answers a request that a guard turned down.
func refuse(w http.ResponseWriter, status int, api bool, why string) {
	noStore(w.Header())
	if api {
		rpc.WriteError(w, status, redact.String(why))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(why + "\n"))
}
