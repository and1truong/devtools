// Package redact masks anything that looks like a token in text that is shown
// to the user or logged (docs/plan/04-security.md section 3).
package redact

import (
	"errors"
	"io"
	"regexp"
	"strings"
)

const mask = "***"

// longRun is the length from which an unbroken run of key-like characters is
// treated as a secret.
const longRun = 32

var (
	anthropicKey = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]+`)
	bearer       = regexp.MustCompile(`(Bearer )\S+`)
	assignment   = regexp.MustCompile(`(?i)((?:token|key|secret)["'=: ]+)\S{8,}`)
	// Standard base64 and hex. "=" is padding, so it only ends a run:
	// "path=/a/b" is two runs.
	base64Run = regexp.MustCompile(`[A-Za-z0-9+/]{32,}={0,2}`)
	// URL-safe base64, whose "-" and "_" would split a base64Run.
	base64URLRun = regexp.MustCompile(`[A-Za-z0-9_-]{32,}`)
)

// String returns s with tokens replaced by "***".
func String(s string) string {
	s = anthropicKey.ReplaceAllLiteralString(s, mask)
	s = bearer.ReplaceAllString(s, "${1}"+mask)
	s = assignment.ReplaceAllString(s, "${1}"+mask)
	s = base64Run.ReplaceAllStringFunc(s, maskBase64)
	return base64URLRun.ReplaceAllStringFunc(s, maskBase64URL)
}

// maskBase64 masks a long base64 or hex run. "/" is a base64 character, so a
// file path matches too; a run that reads as a path is judged one segment at a
// time, which keeps paths in error messages readable.
func maskBase64(run string) string {
	isPath := !strings.ContainsAny(run, "+=") &&
		(strings.HasPrefix(run, "/") || strings.Count(run, "/") >= 2)
	if !isPath {
		return mask
	}
	segments := strings.Split(run, "/")
	for i, s := range segments {
		if len(s) >= longRun {
			segments[i] = mask
		}
	}
	return strings.Join(segments, "/")
}

// maskBase64URL masks a long URL-safe run only when it mixes upper case, lower
// case and digits, as random keys do; session ids (UUIDs) and slugs stay.
func maskBase64URL(run string) string {
	var upper, lower, digit bool
	for _, r := range run {
		switch {
		case 'A' <= r && r <= 'Z':
			upper = true
		case 'a' <= r && r <= 'z':
			lower = true
		case '0' <= r && r <= '9':
			digit = true
		}
	}
	if upper && lower && digit {
		return mask
	}
	return run
}

// Error returns err with its message redacted. An error whose message needs no
// change is returned as it is, so errors.Is keeps working on it.
func Error(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if clean := String(msg); clean != msg {
		return errors.New(clean)
	}
	return err
}

// Writer returns a writer that redacts what it writes to w. Each Write is
// redacted on its own: it suits the log package, which writes a whole entry at
// once.
func Writer(w io.Writer) io.Writer { return writer{w} }

type writer struct{ w io.Writer }

func (w writer) Write(p []byte) (int, error) {
	if _, err := io.WriteString(w.w, String(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}
