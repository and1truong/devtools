package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// secretSize is the length, in bytes, of the launch token and the cookie
// secret.
const secretSize = 32

// Secrets are the two secrets of a run (WR3): the launch token, which signs a
// browser in once, and the value of the cookie it then holds. They live in
// memory; the token is also in the launch URL file. Nothing prints them.
type Secrets struct {
	token  string // base64url, as it appears in the launch URL
	cookie string // base64url
}

// NewSecrets makes both from crypto/rand.
func NewSecrets() (Secrets, error) { return NewSecretsFrom(rand.Reader) }

// NewSecretsFrom makes both from r, which tests may fix.
func NewSecretsFrom(r io.Reader) (Secrets, error) {
	var s Secrets
	for _, dst := range []*string{&s.token, &s.cookie} {
		b := make([]byte, secretSize)
		if _, err := io.ReadFull(r, b); err != nil {
			return Secrets{}, fmt.Errorf("secrets: %w", err)
		}
		*dst = base64.RawURLEncoding.EncodeToString(b)
	}
	return s, nil
}

// LaunchURL is the address that signs a browser in.
func (s Secrets) LaunchURL(port int) string {
	return "http://" + Host + ":" + strconv.Itoa(port) + "/auth?t=" + s.token
}

// Format, String and GoString keep the secrets out of whatever prints them.
func (Secrets) Format(f fmt.State, _ rune) { io.WriteString(f, "Secrets") }
func (Secrets) String() string             { return "Secrets" }
func (Secrets) GoString() string           { return "Secrets" }

// CookieName names the cookie of the app on this port: cookies are shared
// between ports of one host, so two runs must not overwrite each other's.
func CookieName(port int) string { return "ccweb_" + strconv.Itoa(port) }

// equal compares in constant time.
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// authenticated reports whether the request carries the cookie of this run.
func (s *Server) authenticated(r *http.Request) bool {
	name := CookieName(s.cfg.Port)
	ok := false
	for _, c := range r.Cookies() {
		// Every cookie of the name is compared, so the time does not tell
		// which one matched.
		if c.Name == name && equal(c.Value, s.cfg.Secrets.cookie) {
			ok = true
		}
	}
	return ok
}

// handleAuth is GET /auth?t=<token>: sign in and go to the app.
func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	noStore(w.Header())
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !equal(r.URL.Query().Get("t"), s.cfg.Secrets.token) {
		writePage(w, http.StatusForbidden, badLink)
		return
	}
	// No Domain and no Max-Age: it ends with the browser session. Secure is
	// impossible on http.
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName(s.cfg.Port),
		Value:    s.cfg.Secrets.cookie,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
