package artifacts

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"ccviewer/internal/redact"
)

// Metadata validation (spec 09 lines 11 and 21). Lengths are in characters.

const (
	maxTitleRunes       = 200
	maxDescriptionRunes = 2000
	maxTagRunes         = 40
	maxTags             = 30
	maxOriginNameRunes  = 200
	// maxShownTagRunes is where an error cuts the tag it names.
	maxShownTagRunes = 80
)

// cutRunes returns the first n characters of s.
func cutRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// cleanTitle returns the title as an edit stores it. A new artifact may come
// without one: deriveTitle then makes it.
func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return "", ErrTitleRequired
	case strings.ContainsAny(title, "\r\n"):
		return "", ErrTitleLines
	case utf8.RuneCountInString(title) > maxTitleRunes:
		return "", ErrTitleLong
	}
	return title, nil
}

// cleanDescription returns the description with line feeds as its only line
// breaks and no space around it.
func cleanDescription(description string) (string, error) {
	description = strings.ReplaceAll(description, "\r\n", "\n")
	description = strings.TrimSpace(strings.ReplaceAll(description, "\r", "\n"))
	if utf8.RuneCountInString(description) > maxDescriptionRunes {
		return "", ErrDescriptionLong
	}
	return description, nil
}

// normalizeTag lowercases a tag and keeps its letters, their accents and its
// digits, with one hyphen for each run of spaces and hyphens between them. The
// result is NFC, so one tag typed in two ways is one. These rules are stricter
// than those of session tags, on purpose.
func normalizeTag(tag string) string {
	var b strings.Builder
	gap := false
	// A mark stays only after the character it belongs to.
	kept := false
	for _, r := range strings.ToLower(norm.NFC.String(tag)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap, kept = false, true
			b.WriteRune(r)
		case kept && unicode.In(r, unicode.Mn, unicode.Mc):
			b.WriteRune(r)
		default:
			gap = gap || r == '-' || unicode.IsSpace(r)
			kept = false
		}
	}
	// Lowercasing and what was removed can leave characters that compose.
	return norm.NFC.String(b.String())
}

// cleanTags returns the tags as they are stored: normalized, without empty ones
// and repeats, sorted. The result is never nil.
func cleanTags(tags []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		if tag = normalizeTag(tag); tag != "" && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	for _, tag := range out {
		if utf8.RuneCountInString(tag) > maxTagRunes {
			// Composed here from what the user typed.
			if short := cutRunes(tag, maxShownTagRunes); short != tag {
				tag = short + "…"
			}
			return nil, redact.Safe(fmt.Sprintf(`tag "%s" longer than %d chars`, tag, maxTagRunes))
		}
	}
	if len(out) > maxTags {
		return nil, ErrTooManyTags
	}
	slices.Sort(out)
	return out, nil
}

// cleanOriginName returns the name of what was supplied as it is recorded:
// valid UTF-8 without control characters, trimmed, at most 200 characters.
func cleanOriginName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	return strings.TrimSpace(cutRunes(strings.TrimSpace(name), maxOriginNameRunes))
}
