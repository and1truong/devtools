package artifactfs

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// originKeySize is the length of the secret of an OriginKey.
const originKeySize = 32

// OriginKey is the secret of an installation from which the hosts of artifacts
// are made. Whoever has it can name the origin of any artifact, so it stays in
// the program: it is never sent to a page, returned by a binding or logged.
// The zero value holds none and must not be used.
type OriginKey struct {
	// A pointer to a string: fmt shows its address wherever it meets it, even
	// where it opens pointers to arrays and structs and Format is not asked.
	secret *string
}

// NewOriginKey takes a copy of the 32 bytes of secret.
func NewOriginKey(secret []byte) (OriginKey, error) {
	if len(secret) != originKeySize {
		return OriginKey{}, fmt.Errorf("origin key: %d bytes, want %d", len(secret), originKeySize)
	}
	kept := string(secret)
	return OriginKey{secret: &kept}, nil
}

// Format keeps the secret out of whatever prints a key.
func (OriginKey) Format(f fmt.State, _ rune) { io.WriteString(f, "OriginKey") }

// Host is the host of an artifact's own origin: "h" and the first 16 hex digits
// of the HMAC-SHA-256 of its id. Every artifact has its own, so the webview
// keeps the files and storage of one from the script of another (R1). Nobody
// without the key can work it out from the id, which is what keeps one artifact
// from embedding the files of another: WKWebView lets a page load a script, a
// stylesheet or an image from any host it can name (R12). It is short enough
// for the DNS label that WebView2 makes of it.
//
// It panics on the zero value: hosts made with no secret could be worked out.
func (k OriginKey) Host(id string) string {
	if k.secret == nil {
		panic("artifactfs: no origin key")
	}
	mac := hmac.New(sha256.New, []byte(*k.secret))
	mac.Write([]byte(id))
	return "h" + hex.EncodeToString(mac.Sum(nil)[:8])
}
