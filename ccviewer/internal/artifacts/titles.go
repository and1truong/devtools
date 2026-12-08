package artifacts

import (
	"html"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The title of a new artifact that comes without one (spec 09 line 39, spec 10
// section 5). The rules for what a TSX file says about itself are shared with
// the TSX tool through testdata/tsx-titles.json.

const (
	// maxEntryRead is how much of an entry file is read for the title and the
	// preview; the others bound the search within it.
	maxEntryRead     = 1 << 20
	maxHTMLTitleScan = 64 << 10
	maxAtTitleLines  = 50
	untitled         = "Untitled"
)

// head returns at most the first n bytes of b.
func head(b []byte, n int) []byte { return b[:min(len(b), n)] }

// trimKnownExt removes the extension of a file an artifact can be made from.
func trimKnownExt(name string) string {
	ext := path.Ext(name)
	switch strings.ToLower(ext) {
	case ".html", ".htm", ".md", ".tsx", ".jsx", ".zip":
		return name[:len(name)-len(ext)]
	}
	return name
}

// cleanDerived makes one line of a title found somewhere: control characters
// are spaces, spaces are collapsed, 200 characters at most.
func cleanDerived(title string) string {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(title, ""))
	return strings.TrimSpace(cutRunes(strings.Join(strings.Fields(title), " "), maxTitleRunes))
}

// deriveTitle returns the title of an artifact of a kind whose entry file
// starts with content: what the content says, else the original name without
// its extension, else "Untitled".
func deriveTitle(kind string, content []byte, originName string) string {
	if title := contentTitle(kind, content); title != "" {
		return title
	}
	name := trimKnownExt(originName)
	// "index" says nothing about a component.
	if kind == KindTSX && strings.EqualFold(name, "index") {
		name = ""
	}
	if title := cleanDerived(name); title != "" {
		return title
	}
	return untitled
}

// contentTitle is what an entry file of a kind, which starts with content, says
// its title is, "" for nothing.
func contentTitle(kind string, content []byte) string {
	content = head(content, maxEntryRead)
	var found string
	switch kind {
	case KindHTML:
		found = htmlTitle(head(content, maxHTMLTitleScan))
	case KindMarkdown:
		found = markdownTitle(content)
	case KindTSX:
		found = tsxTitle(content)
	}
	return cleanDerived(found)
}

// File names that say nothing about a component.
var genericFileNames = []string{"app", "main", "index"}

// formTitle is the title the create form starts with (spec 09 line 73), which
// may be none: the form then asks for one. Unlike deriveTitle, which must name
// every artifact, it takes no file name for Markdown and has no "Untitled".
func formTitle(kind, source string, files int, content []byte, originName string) string {
	// A folder or zip that holds nothing but a component.
	if kind == KindTSX && source != SourceFile && files == 1 {
		return ""
	}
	if title := contentTitle(kind, content); title != "" || kind == KindMarkdown {
		return title
	}
	name := cleanDerived(trimKnownExt(originName))
	if kind == KindTSX && slices.Contains(genericFileNames, strings.ToLower(name)) {
		return ""
	}
	return name
}

// A title element, or what a title element in it would not be one: a comment, a
// script or a style sheet. Whichever starts first takes the text.
var htmlTitlePattern = regexp.MustCompile(`(?is)<!--.*?(?:-->|\z)` +
	`|<script\b.*?(?:</script\s*>|\z)` +
	`|<style\b.*?(?:</style\s*>|\z)` +
	`|<title(?:[\s/][^>]*)?>(.*?)</title\s*>`)

func htmlTitle(doc []byte) string {
	for _, m := range htmlTitlePattern.FindAllSubmatchIndex(doc, -1) {
		if m[2] >= 0 {
			return html.UnescapeString(string(doc[m[2]:m[3]]))
		}
	}
	return ""
}

// markdownTitle is the first "# " heading outside code blocks.
func markdownTitle(doc []byte) string {
	for line := range textLines(doc) {
		if rest, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(rest) != "" {
			return rest
		}
	}
	return ""
}

// tsxTitle is what a component says about itself: the "@title" comment, else
// the name of the default export. "" for neither.
func tsxTitle(src []byte) string {
	text := strings.TrimPrefix(string(src), "\ufeff")
	if title := atTitle(text); title != "" {
		return title
	}
	return exportTitle(text)
}

// "@title X" in a "//", "/*" or " *" comment that starts its line.
var atTitlePattern = regexp.MustCompile(`^[ \t]*(?://+|/\*+|\*)[ \t]*@title[ \t]+(.*)$`)

func atTitle(src string) string {
	n := 0
	for line := range strings.Lines(src) {
		if n++; n > maxAtTitleLines {
			break
		}
		m := atTitlePattern.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		text, _, _ := strings.Cut(m[1], "*/")
		if title := cleanDerived(text); title != "" {
			return title
		}
	}
	return ""
}

// A name may hold combining marks: Vietnamese written decomposed has them after
// its letters.
const identifier = `([\p{L}_$][\p{L}\p{Mn}\p{Mc}\p{N}_$]*)`

// The forms of a default export that name the component. A wrapped one, such as
// "export default memo(Chart)", does not.
var defaultExports = []*regexp.Regexp{
	regexp.MustCompile(`\bexport\s+default\s+(?:async\s+)?function(?:\s*\*\s*|\s+)` + identifier),
	regexp.MustCompile(`\bexport\s+default\s+(?:abstract\s+)?class\s+` + identifier),
	regexp.MustCompile(`\bexport\s+default\s+` + identifier + `[ \t\r]*(?:;|\n|$)`),
	regexp.MustCompile(`\bexport\s*\{[^{}]*?` + identifier + `\s+as\s+default\b`),
}

// What those patterns can take for a name and is not one.
var notNames = []string{"abstract", "async", "await", "class", "extends", "false", "function",
	"implements", "new", "null", "this", "true", "undefined"}

// Names that say nothing about a component.
var genericNames = []string{"app", "main", "index", "component", "default", "root", "page"}

func exportTitle(src string) string {
	code := codeOnly(src)
	name, at := "", len(code)
	for _, pattern := range defaultExports {
		m := pattern.FindStringSubmatchIndex(code)
		if m != nil && m[0] < at && !slices.Contains(notNames, code[m[2]:m[3]]) {
			name, at = code[m[2]:m[3]], m[0]
		}
	}
	if slices.Contains(genericNames, strings.ToLower(name)) {
		return ""
	}
	return splitCapitals(name)
}

// splitCapitals puts the words of a name apart: "RampUpDashboard" is "Ramp Up
// Dashboard", and a run of capitals stays together, as in "API Report".
func splitCapitals(name string) string {
	runes := []rune(name)
	var b strings.Builder
	// before is the last letter or digit, past any combining marks on it.
	var before rune
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			if unicode.IsLower(before) || unicode.IsDigit(before) ||
				unicode.IsUpper(before) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
		if !unicode.IsMark(r) {
			before = r
		}
	}
	return b.String()
}

// codeOnly returns a script with its comments, strings and template literals
// blanked, so that an "export default" quoted in one is not taken for the real
// one. It is not a parser: a quote or "/*" that is never closed, as text inside
// JSX can have, counts as ordinary text.
func codeOnly(src string) string {
	out := []byte(src)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	// Once one "/*" has no end, no later one has.
	openComment := false
	for i := 0; i < len(src); i++ {
		switch c := src[i]; {
		case c == '\\':
			i++ // an escaped character of a regular expression
		case c == '/' && strings.HasPrefix(src[i:], "//"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			blank(i, i+end)
			i += end - 1
		case c == '/' && !openComment && strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				openComment = true
				continue
			}
			blank(i, i+end+4)
			i += end + 3
		case c == '"' || c == '\'' || c == '`':
			if end := closingQuote(src, i); end > 0 {
				blank(i, end+1)
				i = end
			}
		}
	}
	return string(out)
}

// closingQuote returns where the string opened at open ends, or -1. Only a
// template literal goes past the end of a line.
func closingQuote(src string, open int) int {
	quote := src[open]
	for i := open + 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case quote:
			return i
		case '\n':
			if quote != '`' {
				return -1
			}
		}
	}
	return -1
}
