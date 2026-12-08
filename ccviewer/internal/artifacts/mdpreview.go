package artifacts

import (
	"iter"
	"regexp"
	"strings"
)

// The preview of a Markdown artifact (spec 09 line 29), computed once, at
// creation.

const (
	maxPreviewHeads     = 3
	maxPreviewParaRunes = 300
	// maxPreviewLineRunes bounds the title and each heading, which every list
	// of artifacts carries.
	maxPreviewLineRunes = 200
)

// MDPreview is what the thumbnail of a Markdown artifact shows.
type MDPreview struct {
	Title string   `json:"title"`
	Heads []string `json:"heads"`
	Para  string   `json:"para"`
}

// A link or an image, whose text is the first group.
var mdLink = regexp.MustCompile(`!?\[([^\[\]]*)\](?:\((?:[^()]|\([^()]*\))*\)|\[[^\[\]]*\])`)

var mdMarks = strings.NewReplacer("*", "", "_", "", "`", "", ">", "")

// plainText returns a line without its marks, links as their text.
func plainText(line string) string {
	// A few rounds, for an image inside a link.
	for range 3 {
		line = mdLink.ReplaceAllString(line, "$1")
	}
	return strings.TrimSpace(mdMarks.Replace(line))
}

// fenceMarks returns the marks that open a code block on line, which has no
// leading space, or "" for none.
func fenceMarks(line string) string {
	if line == "" || line[0] != '`' && line[0] != '~' {
		return ""
	}
	n := len(line) - len(strings.TrimLeft(line, line[:1]))
	// "```a```" is inline code.
	if n < 3 || line[0] == '`' && strings.Contains(line[n:], "`") {
		return ""
	}
	return line[:n]
}

// textLines are the lines of a Markdown document outside its code blocks.
func textLines(doc []byte) iter.Seq[string] {
	return func(yield func(string) bool) {
		text := strings.TrimPrefix(strings.ToValidUTF8(string(doc), ""), "\ufeff")
		fence := ""
		for line := range strings.Lines(text) {
			line = strings.TrimRight(line, "\r\n")
			trimmed := strings.TrimSpace(line)
			if fence != "" {
				// Closed by at least as many of the same mark, alone.
				if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
					fence = ""
				}
				continue
			}
			if fence = fenceMarks(trimmed); fence != "" {
				continue
			}
			if !yield(line) {
				return
			}
		}
	}
}

// markdownPreview reads the start of a Markdown file, no further than
// maxEntryRead.
func markdownPreview(doc []byte) MDPreview {
	p := MDPreview{Heads: []string{}}
	for line := range textLines(head(doc, maxEntryRead)) {
		if rest, ok := strings.CutPrefix(line, "# "); ok {
			if p.Title == "" {
				p.Title = cutRunes(plainText(rest), maxPreviewLineRunes)
			}
			continue
		}
		rest, ok := strings.CutPrefix(line, "## ")
		if !ok {
			rest, ok = strings.CutPrefix(line, "### ")
		}
		if ok {
			if h := plainText(rest); h != "" && len(p.Heads) < maxPreviewHeads {
				p.Heads = append(p.Heads, cutRunes(h, maxPreviewLineRunes))
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		// Quotes, tables, lists, headings, rules and numbers are not plain
		// paragraphs.
		if p.Para != "" || trimmed == "" || strings.ContainsRune(">|*#-0123456789", rune(trimmed[0])) {
			continue
		}
		p.Para = cutRunes(plainText(trimmed), maxPreviewParaRunes)
	}
	return p
}
