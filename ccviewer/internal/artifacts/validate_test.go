package artifacts

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/redact"
)

func TestArtSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Weekly Report":                     "weekly-report",
		"  --Hello,   World!!--  ":          "hello-world",
		"v1.2 (final)":                      "v1-2-final",
		"Phân tích":                         "phan-tich",
		"Báo cáo tài chính":                 "bao-cao-tai-chinh",
		"Ba\u0301o ca\u0301o":               "bao-cao",
		"Đổi tên":                           "doi-ten",
		"Straße":                            "stra-e", // a letter of its own, not an accented one
		"日本語":                               "",
		"":                                  "",
		"---":                               "",
		"\u212Aelvin":                       "kelvin", // the Kelvin sign decomposes to K
		strings.Repeat("a", 70):             strings.Repeat("a", 60),
		strings.Repeat("a", 59) + " bcd":    strings.Repeat("a", 59),
		strings.Repeat("ab ", 30):           strings.Repeat("ab-", 19) + "ab",
		"NEW":                               "new",
		"a\x00b\\c/d":                       "a-b-c-d",
		string([]byte{0xff, 'x', 0xfe, 61}): "x",
	} {
		got := artSlug(in)
		if got != want {
			t.Errorf("artSlug(%q) = %q, want %q", in, got, want)
		}
		if got != "" && !artifactfs.ValidID(got) && !reserved(got) {
			t.Errorf("artSlug(%q) = %q, which is not an id", in, got)
		}
	}
}

func TestSlugBase(t *testing.T) {
	for _, c := range []struct{ requested, title, origin, want string }{
		{"phan-tich", "Phân tích", "a.html", "phan-tich"},
		{strings.Repeat("a", 64), "T", "", strings.Repeat("a", 64)},
		// A slug that is not an id is ignored.
		{"Not Valid", "My Title", "a.html", "my-title"},
		{"-x", "My Title", "", "my-title"},
		{"x-", "My Title", "", "my-title"},
		{"../x", "My Title", "", "my-title"},
		{strings.Repeat("a", 65), "My Title", "", "my-title"},
		{"", "Phân tích", "a.html", "phan-tich"},
		{"", "日本語", "Notes 2026.MD", "notes-2026"},
		{"", "日本語", "報告.html", "artifact"},
		{"", "", "", "artifact"},
		// Reserved words are kept here and numbered by nextID.
		{"new", "Other", "", "new"},
		{"", "Trash", "", "trash"},
	} {
		if got := slugBase(c.requested, c.title, c.origin); got != c.want {
			t.Errorf("slugBase(%q, %q, %q) = %q, want %q", c.requested, c.title, c.origin, got, c.want)
		}
	}
}

func TestCandidateID(t *testing.T) {
	long := strings.Repeat("a", 64)
	for _, c := range []struct {
		base string
		n    int
		want string
	}{
		{"report", 1, "report"},
		{"report", 2, "report-2"},
		{"report", 11, "report-11"},
		{long, 1, long},
		{long, 2, strings.Repeat("a", 62) + "-2"},
		{long, 100, strings.Repeat("a", 60) + "-100"},
		{strings.Repeat("a", 61) + "-bb", 2, strings.Repeat("a", 61) + "-2"},
	} {
		got := candidateID(c.base, c.n)
		if got != c.want {
			t.Errorf("candidateID(%q, %d) = %q, want %q", c.base, c.n, got, c.want)
		}
		if !artifactfs.ValidID(got) {
			t.Errorf("%q is not an id", got)
		}
	}
}

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]struct {
		title string
		err   error
	}{
		"  A title \n":           {"A title", nil},
		strings.Repeat("é", 200): {strings.Repeat("é", 200), nil},
		strings.Repeat("é", 201): {"", ErrTitleLong},
		" \t\n ":                 {"", ErrTitleRequired},
		"two\nlines":             {"", ErrTitleLines},
		"two\rlines":             {"", ErrTitleLines},
	} {
		got, err := cleanTitle(in)
		if got != want.title || !errors.Is(err, want.err) {
			t.Errorf("cleanTitle(%.20q) = %.20q, %v", in, got, err)
		}
	}
}

func TestCleanDescription(t *testing.T) {
	got, err := cleanDescription("  one\r\ntwo\rthree\n\nfour \r\n")
	if err != nil || got != "one\ntwo\nthree\n\nfour" {
		t.Errorf("%q, %v", got, err)
	}
	// The limit applies to what is stored.
	if _, err := cleanDescription(" " + strings.Repeat("đ\r\n", 1000) + " "); err != nil {
		t.Errorf("1999 characters after trimming: %v", err)
	}
	if _, err := cleanDescription(strings.Repeat("đ", 2001)); !errors.Is(err, ErrDescriptionLong) {
		t.Errorf("2001 characters: %v", err)
	}
}

func TestCleanTags(t *testing.T) {
	got, err := cleanTags([]string{
		"Q3 Report", "  --c++--  ", "Đà Nẵng", "snake_case", "a - - b", "q3-report",
		"", "!!!", "-", "日本 ٣", "tab\tand\nline", "a.b",
	})
	want := []string{"a-b", "ab", "c", "q3-report", "snakecase", "tab-and-line", "đà-nẵng", "日本-٣"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("cleanTags = %q, %v, want %q", got, err, want)
	}
	if got, err := cleanTags(nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no tags = %#v, %v", got, err)
	}

	many := make([]string, 30)
	for i := range many {
		many[i] = "t" + strconv.Itoa(i)
	}
	// Repeats and empty ones do not count towards the limit.
	if _, err := cleanTags(append(many, "T0", "?")); err != nil {
		t.Errorf("30 tags: %v", err)
	}
	if _, err := cleanTags(append(many, "one-more")); !errors.Is(err, ErrTooManyTags) {
		t.Errorf("31 tags: %v", err)
	}
	if _, err := cleanTags([]string{strings.Repeat("é", 40)}); err != nil {
		t.Errorf("40 characters: %v", err)
	}
}

// Accents stay, and one tag written composed or decomposed is one. Spelled with
// escapes so that no editor can change the form.
func TestCleanTagsUnicode(t *testing.T) {
	got, err := cleanTags([]string{
		"b\u00e1o", "Ba\u0301o", "B\u00c1O", // báo
		"\u0110o\u0302\u0309i te\u0302n",       // Đổi tên, decomposed
		"q\u030c",                              // no composed form: the mark stays
		"\u0939\u093f\u0928\u094d\u0926\u0940", // Hindi, whose vowels are marks
		"\u0301x", "y!\u0301z", "-\u0302",      // marks with nothing to sit on
	})
	want := []string{"b\u00e1o", "q\u030c", "x", "yz", "\u0111\u1ed5i-t\u00ean", "\u0939\u093f\u0928\u094d\u0926\u0940"}
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("cleanTags = %+q, %v, want %+q", got, err, want)
	}
	// Normalizing again changes nothing.
	if again, err := cleanTags(got); err != nil || !slices.Equal(again, got) {
		t.Errorf("again = %+q, %v", again, err)
	}
	// The limit counts what is stored.
	if _, err := cleanTags([]string{strings.Repeat("a\u0301", 40)}); err != nil {
		t.Errorf("40 characters, decomposed: %v", err)
	}
}

// The error names the tag the user typed, even one that looks like a token, and
// stays short.
func TestTagTooLong(t *testing.T) {
	tag := "Abcdefgh1234567890Abcdefgh1234567890Abcde"
	_, err := cleanTags([]string{tag})
	want := `tag "` + strings.ToLower(tag) + `" longer than 40 chars`
	if err == nil || redact.Error(err).Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
	_, err = cleanTags([]string{strings.Repeat("x", 100000)})
	if err == nil || len(err.Error()) > 200 || !strings.Contains(err.Error(), "…") {
		t.Errorf("error of %d bytes", len(err.Error()))
	}
}

// Redaction must leave the fixed messages as the pages expect them.
func TestMessagesSurviveRedaction(t *testing.T) {
	for _, e := range []error{ErrBadID, ErrNotFound, ErrInTrash, ErrNotInTrash, ErrNotMarkdown,
		ErrTitleRequired, ErrTitleLines, ErrTitleLong, ErrDescriptionLong, ErrTooManyTags} {
		if got := redact.Error(e); got != e {
			t.Errorf("%q became %q", e, got)
		}
	}
}

func TestCleanOriginName(t *testing.T) {
	for in, want := range map[string]string{
		"  report.html ":                  "report.html",
		"a\x00b\tc\nd\u0085e":             "abcde",
		"bad\xff\xfeutf":                  "badutf",
		"\x01  \x02":                      "",
		strings.Repeat("é", 250):          strings.Repeat("é", 200),
		strings.Repeat("a", 199) + " bcd": strings.Repeat("a", 199),
	} {
		if got := cleanOriginName(in); got != want {
			t.Errorf("cleanOriginName(%.30q) = %.30q, want %.30q", in, got, want)
		}
	}
}
