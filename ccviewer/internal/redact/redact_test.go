package redact

import (
	"bytes"
	"errors"
	"io/fs"
	"log"
	"strings"
	"testing"
)

// The secrets below are made up; they are assembled from pieces so that no
// scanner mistakes this file for a leak.
var (
	fakeAnthropic = "sk-ant-" + "api03-AbC_dEf-123"
	fakeHex       = strings.Repeat("0123456789abcdef", 4)
	fakeBase64    = "QUJDREVGR0hJSktMTU5PUFFSU1RVVldY" + "WVphYmNkZWY+Zw=="
	fakeSlashed   = "wJalrXUtnFEMI/K7MDENGbPxRfiCYEXAMPLEKEYabc"
	fakeURLSafe   = "ya29-A0ARrdaM_9xQmZ2pLw8" + "-Tn4VbK7sHcJ3fDgE1"
)

func TestStringMasksSecrets(t *testing.T) {
	cases := []struct{ name, in, want, secret string }{
		{"anthropic key", "bad credential " + fakeAnthropic + " rejected", "bad credential *** rejected", fakeAnthropic},
		{"bearer", "header Authorization: Bearer abc.def-ghi rejected", "header Authorization: Bearer *** rejected", "abc.def"},
		{"token assignment", "token=abcd1234efgh failed", "token=*** failed", "abcd1234"},
		{"quoted secret", `{"client_secret": "hunter2hunter2"}`, `{"client_secret": "***`, "hunter2"},
		{"api key, upper case", "API_KEY: s3cr3tv4lue!", "API_KEY: ***", "s3cr3t"},
		{"hex", "digest " + fakeHex + " mismatch", "digest *** mismatch", fakeHex},
		{"base64 with padding", "got " + fakeBase64, "got ***", "QUJDREVG"},
		{"base64 with one slash", "got " + fakeSlashed + " here", "got *** here", "wJalrXUtnFEMI"},
		{"url-safe base64", "got " + fakeURLSafe + " here", "got *** here", "A0ARrdaM"},
		{"long path segment", "open /tmp/" + fakeHex + "/f: denied", "open /tmp/***/f: denied", fakeHex},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := String(c.in)
			if got != c.want {
				t.Errorf("String(%q) = %q, want %q", c.in, got, c.want)
			}
			if strings.Contains(got, c.secret) {
				t.Errorf("secret survived: %q", got)
			}
		})
	}
}

func TestStringKeepsOrdinaryText(t *testing.T) {
	for _, s := range []string{
		"",
		"database schema 7 is newer than this app (1)",
		"open /Users/someone/Library/Application Support/CC Viewer/config.yaml: permission denied",
		"path=/Users/someone/Library/Application/config.yaml",
		"session 1b4e28ba-2fa1-11d2-883f-0016d3cca427 not found",
		"artifact my-very-long-artifact-title-about-quarterly-results not found",
		"yaml: unmarshal errors:\n  line 3: field sesions_dir not found in type config.File",
		"line 1: field api_token not found in type config.File",
		"already generating",
	} {
		if got := String(s); got != s {
			t.Errorf("String(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestError(t *testing.T) {
	if Error(nil) != nil {
		t.Error("Error(nil) is not nil")
	}
	if err := Error(fs.ErrNotExist); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("clean error was replaced: %v", err)
	}
	err := Error(errors.New("call failed: " + fakeAnthropic))
	if got := err.Error(); got != "call failed: ***" {
		t.Errorf("redacted error = %q", got)
	}
}

func TestWriterRedactsLogEntries(t *testing.T) {
	var buf bytes.Buffer
	logger := log.New(Writer(&buf), "", 0)
	logger.Printf("claude said %s", fakeAnthropic)
	if got := buf.String(); got != "claude said ***\n" {
		t.Errorf("logged %q", got)
	}
}
