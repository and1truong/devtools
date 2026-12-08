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

const (
	// longRun is the length from which an unbroken run of key-like characters
	// is treated as a secret.
	longRun = 32
	// longSegment is that length for a segment of a path which mixes upper
	// case, lower case and digits.
	longSegment = 20
	// minValue is the shortest value of a keyword or a scheme that is masked.
	minValue = 8
	// A part of a name up to shortPart long may be anything; up to longPart it
	// must be made of words.
	shortPart = 8
	longPart  = 24
)

var (
	anthropicKey = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]+`)
	// The user, and password if any, of a URL: "scheme://userinfo@host".
	userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/?#\s"']+@`)
	// An HTTP authentication scheme and what follows it.
	authScheme = regexp.MustCompile(`(?i)(bearer|basic)[ \t]+(\S+)`)
	// The text before the credentials of an Authorization header.
	authHeader = regexp.MustCompile(`(?i)authorization["']?[ \t]*[:=][ \t]*["']?(?:bearer|basic)[ \t]+$`)
	// A keyword that names a secret, and the separator before its value.
	assignment = regexp.MustCompile(`(?i)(password|passwd|pwd|secret|token|key|credentials?|auth)(["'=: ]+)`)
	// A word, or an identifier made of words, as in an ordinary sentence.
	proseWord = regexp.MustCompile(`^[A-Za-z]?[a-z]*(?:[-_'][a-z]+)*$`)
	// A part of a readable name: words, then perhaps a short number.
	namePart = regexp.MustCompile(`^(?:(?:[A-Z]+[a-z]*|[a-z]+)*[0-9]{0,4}|[0-9]+)$`)
	// Standard base64 and hex. "=" is padding, so it only ends a run:
	// "path=/a/b" is two runs.
	base64Run = regexp.MustCompile(`[A-Za-z0-9+/]{32,}={0,2}`)
	// URL-safe base64, whose "-" and "_" would split a base64Run.
	base64URLRun = regexp.MustCompile(`[A-Za-z0-9_-]{32,}`)
)

// String returns s with tokens replaced by "***".
func String(s string) string {
	s = anthropicKey.ReplaceAllLiteralString(s, mask)
	s = userinfo.ReplaceAllString(s, "${1}"+mask+"@")
	s = maskAuthSchemes(s)
	s = maskAssignments(s)
	s = base64Run.ReplaceAllStringFunc(s, maskBase64)
	return base64URLRun.ReplaceAllStringFunc(s, maskBase64URL)
}

// maskAuthSchemes masks what follows "Bearer" or "Basic". Both are also
// ordinary words ("basic usage", "bearer token expired"), so unless the scheme
// is written "Bearer" or stands in an Authorization header, what follows is
// masked only when it does not read as prose.
func maskAuthSchemes(s string) string {
	return maskValues(s, authScheme.FindAllStringSubmatchIndex(s, -1), func(m []int) (int, int) {
		value := s[m[4]:m[5]]
		if s[m[2]:m[3]] == "Bearer" || authHeader.MatchString(s[:m[4]]) ||
			len(value) >= minValue && !isProse(value) {
			return m[4], m[5]
		}
		return 0, 0
	})
}

// maskAssignments masks the value given to a keyword such as "token" or
// "password". "=", a quoted value after ":", and ":" after a password or secret
// assign a value, whatever it looks like. A space or a bare ":" also occurs in
// sentences ("token expiration", "load key: permission denied"), so there a
// value that reads as prose, a path or a URL is left to the other rules.
func maskAssignments(s string) string {
	return maskValues(s, assignment.FindAllStringSubmatchIndex(s, -1), func(m []int) (int, int) {
		keyword, sep := strings.ToLower(s[m[2]:m[3]]), s[m[4]:m[5]]
		end := len(s)
		if i := strings.IndexAny(s[m[1]:], " \t\n\f\r"); i >= 0 {
			end = m[1] + i
		}
		value := s[m[1]:end]
		if len(value) < minValue {
			return 0, 0
		}
		// PWD is also the shell's working directory.
		if keyword == "pwd" && isPath(value) {
			return 0, 0
		}
		assigns := strings.Contains(sep, "=")
		if _, after, colon := strings.Cut(sep, ":"); colon {
			assigns = assigns || strings.ContainsAny(after, `"'`) ||
				keyword == "password" || keyword == "passwd" || keyword == "pwd" || keyword == "secret"
		}
		if !assigns && (isProse(value) || isPath(value) || strings.Contains(value, "://")) {
			return 0, 0
		}
		return m[1], end
	})
}

// maskValues masks the part of s that value picks for each match; an empty part
// leaves the match alone. Unlike a regexp replacement it does not consume the
// value of a match it leaves alone, which may hold the next keyword
// ("auth password: x").
func maskValues(s string, matches [][]int, value func(match []int) (start, end int)) string {
	var b strings.Builder
	done := 0
	for _, m := range matches {
		if m[0] < done {
			continue
		}
		start, end := value(m)
		if start == end {
			continue
		}
		b.WriteString(s[done:start])
		b.WriteString(mask)
		done = end
	}
	b.WriteString(s[done:])
	return b.String()
}

// isProse reports whether value, without the punctuation around it, reads as a
// word of a sentence.
func isProse(value string) bool {
	return proseWord.MatchString(strings.Trim(value, ".,;:!?()[]{}<>\"'`"))
}

func isPath(value string) bool {
	for _, prefix := range []string{"/", "~/", "./", "../"} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

// maskBase64 masks a long base64 or hex run. "/" is a base64 character, so a
// file path matches too; a run that reads as a path is judged one segment at a
// time, which keeps paths in error messages readable. A run reads as a path
// when it starts with "/" (as what follows "~" or "." does), or has two or more
// "/" and does not look random: a relative path, or the rest of a path after a
// space, "." or "-".
func maskBase64(run string) string {
	path := !strings.ContainsAny(run, "+=") &&
		(strings.HasPrefix(run, "/") || strings.Count(run, "/") >= 2 && !looksRandom(run))
	if !path {
		return mask
	}
	segments := strings.Split(run, "/")
	for i, s := range segments {
		if len(s) >= longRun || len(s) >= longSegment && mixed(s) {
			segments[i] = mask
		}
	}
	return strings.Join(segments, "/")
}

// looksRandom reports whether a run mixes upper case, lower case and digits and
// has many capitals inside its segments, where names rarely have them.
func looksRandom(run string) bool {
	inner := 0
	for i := 1; i < len(run); i++ {
		if isUpper(rune(run[i])) && run[i-1] != '/' {
			inner++
		}
	}
	return inner >= 4 && mixed(run)
}

// maskBase64URL masks a long URL-safe run only when it mixes upper case, lower
// case and digits, as random keys do, and is not a readable name; session ids
// (UUIDs), slugs and the directory names of projects stay.
func maskBase64URL(run string) string {
	if mixed(run) && !isName(run) {
		return mask
	}
	return run
}

// isName reports whether run is at least three parts joined by "-" or "_", each
// of them short or made of words. The long parts of a random key have digits
// among their letters.
func isName(run string) bool {
	parts := strings.FieldsFunc(run, func(r rune) bool { return r == '-' || r == '_' })
	for _, p := range parts {
		if len(p) > shortPart && (len(p) > longPart || !namePart.MatchString(p)) {
			return false
		}
	}
	return len(parts) >= 3
}

// mixed reports whether s has an upper case letter, a lower case letter and a
// digit.
func mixed(s string) bool {
	var upper, lower, digit bool
	for _, r := range s {
		switch {
		case isUpper(r):
			upper = true
		case 'a' <= r && r <= 'z':
			lower = true
		case '0' <= r && r <= '9':
			digit = true
		}
	}
	return upper && lower && digit
}

func isUpper(r rune) bool { return 'A' <= r && r <= 'Z' }

// Safe is an error whose message the app composed itself, from its own text and
// what the user typed: a validation error that names the value it refuses.
// Error shows it as it is, as that value may look like a token (a long tag, say)
// without being anyone's secret.
//
// Only a message built that way may be a Safe. One that holds the text of
// another error, of the system, the database or Claude Code, must not.
type Safe string

func (s Safe) Error() string { return string(s) }

// Error returns err with its message redacted. An error whose message needs no
// change is returned as it is, so errors.Is keeps working on it. So is a Safe,
// but only by itself: one wrapped in another error is redacted with it.
func Error(err error) error {
	if err == nil {
		return nil
	}
	// Not errors.As: the text around a wrapped Safe is not known to be safe.
	if _, ok := err.(Safe); ok {
		return err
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
