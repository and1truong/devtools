package artifacts

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"ccviewer/internal/artifactfs"
)

// The id of an artifact (spec 09 lines 13 to 19). artifactfs.ValidID is its
// definition, shared with the scheme handler.

const (
	// maxSlugBytes is the longest slug made of a name, maxIDBytes the longest
	// id.
	maxSlugBytes = 60
	maxIDBytes   = 64
	fallbackSlug = "artifact"
)

// reserved reports the two ids that are pages of the app.
func reserved(id string) bool { return id == "new" || id == "trash" }

// unaccent takes the marks off the letters of name and writes đ as d, as the
// slug of the create form does (spec 09 line 15).
func unaccent(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsMark(r):
			return -1
		case r == 'đ' || r == 'Đ':
			return 'd'
		}
		return r
	}, norm.NFD.String(name))
}

// artSlug is the server's slug of a name, without its accents: ASCII letters,
// lowercased, and digits; every run of anything else is one hyphen. So "Phân
// tích" is "phan-tich" (G11, where spec 09 line 17 drops accented letters). It
// may be "".
func artSlug(name string) string {
	name = unaccent(name)
	var slug []byte
	gap := false
	for i := 0; i < len(name) && len(slug) < maxSlugBytes; i++ {
		c := name[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9') {
			gap = true
			continue
		}
		if gap && len(slug) > 0 {
			slug = append(slug, '-')
		}
		gap = false
		slug = append(slug, c)
	}
	return strings.TrimRight(string(slug[:min(len(slug), maxSlugBytes)]), "-")
}

// slugBase is what the id of a new artifact is made from: the slug the page
// asked for when it has the form of an id, else one made of the title, else of
// the original name. It may be a reserved word, which nextID then avoids.
func slugBase(requested, title, originName string) string {
	if artifactfs.ValidID(requested) || reserved(requested) {
		return requested
	}
	for _, name := range []string{title, trimKnownExt(originName)} {
		if slug := artSlug(name); slug != "" {
			return slug
		}
	}
	return fallbackSlug
}

// candidateID is the nth id to try for base: base itself, then base-2, base-3
// and so on, with base cut to leave room for the number.
func candidateID(base string, n int) string {
	if n < 2 {
		return base
	}
	suffix := "-" + strconv.Itoa(n)
	return strings.TrimRight(base[:min(len(base), maxIDBytes-len(suffix))], "-") + suffix
}
