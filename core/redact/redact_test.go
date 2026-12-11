package redact

import (
	"bytes"
	"errors"
	"fmt"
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
	// Public example strings.
	fakeAWS      = "wJalrXUtnFEMI/K7MDENG/" + "bPxRfiCYEXAMPLEKEY"
	fakePassword = "hunter2" + "hunter2"
	fakeBearer   = "abcdefghijklmnopqrstu" + "1234"
	fakeBasic    = "dXNlcjpw" + "YXNzd29yZA"
	fakeSegment  = "Zq3vN8rT" + "k2LmP9xWb4Yc"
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
		{"base64 with slashes", "got " + fakeAWS + " from env", "got *** from env", "wJalrXUtnFEMI"},
		{"credential", "credential: " + fakeAWS, "credential: ***", "wJalrXUtnFEMI"},
		{"bearer, upper case", "AUTHORIZATION: BEARER " + fakeBearer, "AUTHORIZATION: BEARER ***", "abcdefgh"},
		{"bearer, lower case", "sent bearer " + fakeBearer + " twice", "sent bearer *** twice", "abcdefgh"},
		{"letters in a header", "authorization: bearer abcdefgh", "authorization: bearer ***", "abcdefgh"},
		{"basic", "header Authorization: Basic " + fakeBasic + "= rejected", "header Authorization: Basic *** rejected", "dXNlcjpw"},
		{"password", "password=" + fakePassword, "password=***", "hunter2"},
		{"password of letters", "passwd: correcthorse", "passwd: ***", "correct"},
		{"pwd", "login failed, pwd=" + fakePassword, "login failed, pwd=***", "hunter2"},
		{"auth", "auth " + fakePassword + " refused", "auth *** refused", "hunter2"},
		{"keyword after a keyword", "auth password: " + fakePassword, "auth password: ***", "hunter2"},
		{"url password", "get https://user:s3cretP4ssw0rd@example.com/x: timeout", "get https://***@example.com/x: timeout", "s3cretP4"},
		{"url user only", "clone https://" + fakePassword + "@example.com/r", "clone https://***@example.com/r", "hunter2"},
		{"random path segment", "open /tmp/uploads/" + fakeSegment + "/f: denied", "open /tmp/uploads/***/f: denied", fakeSegment},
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
		"authentication failed",
		"auth failed: authentication required",
		"auth token expiration",
		"token expiration is in the past",
		"bearer token expired",
		"basic authentication is not supported",
		"Basic usage: ccviewer [flags]",
		"load key: permission denied",
		"parse token: unexpected end of JSON input",
		`unknown key "sessions_dir"`,
		"read private key /Users/someone/.ssh/id_ed25519: permission denied",
		"PWD=/Users/someone/project",
		"auth: https://example.com/login unreachable",
		"get https://example.com/users/@someone: not found",
		"mail someone@example.com about it",
		"open /Users/someone/.claude/projects/-Users-someone-dev-MyApp2-frontend-service/1b4e28ba-2fa1-11d2-883f-0016d3cca427.jsonl: denied",
		"open /Users/someone/.claude/projects/-Users-someone-Dev-app--claude-worktrees-brave-turing-a1b2c3/x.jsonl: denied",
		"open ~/Projects/WebClient2/internal/components/session/detail.tsx: denied",
		"open ./Sources/App2/ViewModels/SessionList/header.swift: denied",
		"open src/components/sessions/detail/Header2.tsx: denied",
		"mkdir /Users/someone/Library/Application Support/CC Viewer/artifacts/items/report2024: denied",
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

// A message the app composed from what the user typed is shown as it is, even
// when part of it looks like a token. Wrapped in anything else it is redacted.
func TestErrorKeepsSafe(t *testing.T) {
	msg := `tag "` + strings.Repeat("a", 41) + `" longer than 40 chars`
	if String(msg) == msg {
		t.Fatal("the message would be shown anyway: the test proves nothing")
	}
	if got := Error(Safe(msg)); got != error(Safe(msg)) || got.Error() != msg {
		t.Errorf("Error(Safe) = %v", got)
	}
	for name, err := range map[string]error{
		"wrapped": fmt.Errorf("apply: %w", Safe("token="+fakePassword)),
		"joined":  errors.Join(Safe("tag refused"), errors.New("token="+fakePassword)),
		"os":      &fs.PathError{Op: "open", Path: "/tmp/" + fakeHex, Err: fs.ErrPermission},
	} {
		if got := Error(err).Error(); strings.Contains(got, fakePassword) || strings.Contains(got, fakeHex) {
			t.Errorf("%s: secret survived: %q", name, got)
		}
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
