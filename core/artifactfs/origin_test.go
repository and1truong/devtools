package artifactfs

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// testKey is the key of the tests: the bytes 0 to 31.
var testKey = keyFrom(0)

func keyFrom(first byte) OriginKey {
	secret := make([]byte, 32)
	for i := range secret {
		secret[i] = first + byte(i)
	}
	k, err := NewOriginKey(secret)
	if err != nil {
		panic(err)
	}
	return k
}

// computable is the host anyone can work out from an id, which was the host
// before S15.
func computable(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "h" + hex.EncodeToString(sum[:8])
}

// R1: "h" and 16 hex digits of HMAC-SHA-256(key, id).
func TestHandlerHost(t *testing.T) {
	// python3 -c 'import hmac,hashlib; print(hmac.new(bytes(range(32)), b"spike", hashlib.sha256).hexdigest()[:16])'
	if got := testKey.Host("spike"); got != "h6d7a62677cca03d1" {
		t.Errorf("Host(spike) = %q", got)
	}
	for _, id := range []string{"spike", "demo", strings.Repeat("a", 64)} {
		got := testKey.Host(id)
		if !hostPattern.MatchString(got) || len(got) != 17 {
			t.Errorf("%s: %q", id, got)
		}
		if got == computable(id) {
			t.Errorf("%s: the host can be worked out from the id", id)
		}
		if got == keyFrom(1).Host(id) {
			t.Errorf("%s: the host does not depend on the key", id)
		}
	}
	for id, want := range map[string]bool{
		"demo": true, "a-1": true, "a": true,
		"": false, "new": false, "trash": false, "Demo": false, "-a": false, "a-": false, "a/b": false, "a.b": false,
	} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}

// R12: the host that can be worked out is not served, for any file.
func TestHandlerRefusesComputableHost(t *testing.T) {
	h := handlerFor(t, items(t))
	if w := get(h, http.MethodGet, on("demo")+"/a/demo/index.html"); w.Code != http.StatusOK {
		t.Fatalf("own host: %d", w.Code)
	}
	for _, host := range []string{computable("demo"), keyFrom(1).Host("demo"), "h0000000000000000"} {
		if w := get(h, http.MethodGet, "artifact://"+host+"/a/demo/index.html"); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", host, w.Code)
		}
	}
}

func TestHandlerOriginKey(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	k, err := NewOriginKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	before := k.Host("demo")
	secret[0] = 'x'
	if k.Host("demo") != before {
		t.Error("the key follows the caller's bytes")
	}
	secret[0] = '0'
	for _, n := range []int{0, 31, 33} {
		if _, err := NewOriginKey(make([]byte, n)); err == nil {
			t.Errorf("%d bytes accepted", n)
		}
	}

	// Printed or encoded, alone or inside something, it says nothing.
	encoded, err := json.Marshal(struct{ Key OriginKey }{k})
	if err != nil {
		t.Fatal(err)
	}
	said := []string{string(encoded)}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		said = append(said, fmt.Sprintf(verb, k), fmt.Sprintf(verb, &k), fmt.Sprintf(verb, Source{Key: k}),
			fmt.Sprintf(verb, struct{ hidden OriginKey }{k}))
	}
	for _, text := range said {
		for _, form := range []string{
			string(secret), hex.EncodeToString(secret), base64.StdEncoding.EncodeToString(secret),
			"48 49 50", "0x30, 0x31",
		} {
			if bytes.Contains([]byte(text), []byte(form)) {
				t.Errorf("the key shows in %q", text)
			}
		}
	}

	defer func() {
		if recover() == nil {
			t.Error("a host was made without a key")
		}
	}()
	OriginKey{}.Host("demo")
}
