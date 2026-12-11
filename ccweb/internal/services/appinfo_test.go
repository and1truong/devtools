package services

import (
	"errors"
	"testing"

	"devtools/core/appcore"
)

type fakeOpener struct{ opened []string }

func (f *fakeOpener) Open(url string) error {
	f.opened = append(f.opened, url)
	return nil
}

// WR12: only a link that passed appcore.ExternalURL reaches the opener, and the
// opener gets it as it is.
func TestOpenExternalOnlyOpensWhatPassesTheCheck(t *testing.T) {
	op := &fakeOpener{}
	a := NewAppInfo(&appcore.Holder{}, 8123, op)
	for _, url := range []string{
		"https://example.com/x?y=1#z", "http://example.com", "mailto:someone@example.com",
	} {
		if err := a.OpenExternal(url); err != nil {
			t.Errorf("%q: %v", url, err)
		}
	}
	if len(op.opened) != 3 || op.opened[0] != "https://example.com/x?y=1#z" {
		t.Errorf("opened %q", op.opened)
	}
	op.opened = nil
	for _, url := range []string{
		"", " ", "-a Calculator", "--help", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x",
		"ftp://example.com", "//example.com", "example.com", " https://example.com", "https://example.com\n-a",
		"HTTPS:evil", "x-apple.systempreferences:", "/usr/bin/true", "mygo://localhost/", "artifact://x/",
	} {
		if err := a.OpenExternal(url); err == nil {
			t.Errorf("%q was accepted", url)
		}
	}
	if len(op.opened) != 0 {
		t.Errorf("a refused link reached the opener: %q", op.opened)
	}
}

func TestOpenExternalReportsTheOpenersFailure(t *testing.T) {
	failing := openerFunc(func(string) error { return errors.New("no browser") })
	if err := NewAppInfo(&appcore.Holder{}, 8123, failing).OpenExternal("https://example.com"); err == nil {
		t.Error("the failure was swallowed")
	}
}

type openerFunc func(string) error

func (f openerFunc) Open(url string) error { return f(url) }

func TestArtifactURLRefusesBadIDs(t *testing.T) {
	a := NewAppInfo(&appcore.Holder{}, 8123, &fakeOpener{})
	for _, id := range []string{"", "..", "../x", "a/b", "A", "x y", "x.y", "-x"} {
		if _, err := a.ArtifactURL(id); err == nil {
			t.Errorf("%q: no error", id)
		}
	}
	if _, err := a.ArtifactURLs([]string{"ok", ".."}); err == nil {
		t.Error("ArtifactURLs took a bad id")
	}
}
