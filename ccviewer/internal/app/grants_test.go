package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
	"devtools/core/artifacts"
	"devtools/core/store"
	"devtools/core/testenv"
)

// grantFixture is the bound service over an empty library, and a directory for
// what a user might choose.
type grantFixture struct {
	t       *testing.T
	windows *Windows
	service *Artifacts
	dir     string
	// picked is what the next dialog returns.
	picked []string
}

func newGrantFixture(t *testing.T) *grantFixture {
	t.Helper()
	d := testenv.Isolate(t)
	holder := &appcore.Holder{}
	windows := NewWindows(false)
	service := NewArtifacts(holder, windows)
	db, err := store.Open(context.Background(), d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, dir := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(d.Artifacts, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	holder.Publish(&appcore.Deps{Artifacts: artifacts.New(db.DB(), d.Artifacts, nil)})
	f := &grantFixture{t: t, windows: windows, service: service, dir: t.TempDir()}
	service.open = func(mygo.OpenDialogOptions) ([]string, error) { return f.picked, nil } // never the real dialog
	return f
}

func (f *grantFixture) write(name, content string) string {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *grantFixture) link(target, name string) string {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	if err := os.Symlink(target, p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *grantFixture) pick(paths ...string) {
	f.t.Helper()
	f.picked = paths
	if _, err := f.service.PickFiles(context.Background(), "file"); err != nil {
		f.t.Fatal(err)
	}
}

func (f *grantFixture) drop(paths ...string) {
	f.windows.fileDropped(&mygo.FileDropEvent{Paths: paths})
}

// refused checks that neither Inspect nor Create takes the paths, with message.
func (f *grantFixture) refused(message string, paths ...string) {
	f.t.Helper()
	ctx := context.Background()
	if _, err := f.service.Inspect(ctx, paths); err == nil || err.Error() != message {
		f.t.Errorf("Inspect %q: %v, want %q", paths, err, message)
	}
	if _, err := f.service.Create(ctx, artifacts.ArtifactCreate{Paths: paths}); err == nil || err.Error() != message {
		f.t.Errorf("Create %q: %v, want %q", paths, err, message)
	}
	if list, err := f.service.List(ctx); err != nil || len(list.Artifacts) != 0 {
		f.t.Errorf("made %+v, %v", list.Artifacts, err)
	}
}

// taken checks that Inspect and Create both take the path.
func (f *grantFixture) taken(path string) artifacts.ArtifactInspection {
	f.t.Helper()
	ctx := context.Background()
	inspected, err := f.service.Inspect(ctx, []string{path})
	if err != nil {
		f.t.Fatalf("Inspect %q: %v", path, err)
	}
	if _, err := f.service.Create(ctx, artifacts.ArtifactCreate{Paths: []string{path}}); err != nil {
		f.t.Fatalf("Create %q: %v", path, err)
	}
	return inspected
}

func TestGrantsRefuseWhatWasNotHandedOut(t *testing.T) {
	f := newGrantFixture(t)
	page := f.write("page.html", "<p>x</p>")
	f.refused("bad path", page)
	f.refused("bad path", "page.html")
	f.refused("bad path", "")
	// A grant is of that path alone: not of its folder, a neighbour or what is
	// reached from it.
	other := f.write("other.html", "<p>y</p>")
	f.pick(page)
	f.refused("bad path", f.dir)
	f.refused("bad path", other)
	f.refused("bad path", page+"/../other.html")
	f.refused("bad path", page, other)
	// With nothing chosen there is nothing to grant.
	f.refused("Choose a file, folder or zip to continue")
}

func TestGrantsOfPickedAndDroppedPaths(t *testing.T) {
	f := newGrantFixture(t)
	picked := f.write("picked.html", "<p>x</p>")
	f.pick(picked)
	if got := f.taken(picked); got.Entry != "index.html" {
		t.Errorf("%+v", got)
	}
	dropped := f.write("dropped/index.md", "# Dropped")
	folder := filepath.Dir(dropped)
	f.drop(folder)
	if got := f.taken(folder); got.Title != "Dropped" {
		t.Errorf("%+v", got)
	}
	// A grant lasts: a retry needs no new choice.
	f.taken(picked)

	// Several items dropped are all granted, and refused for being several.
	a, b := f.write("a.html", "a"), f.write("b.html", "b")
	f.drop(a, b)
	if _, err := f.service.Inspect(context.Background(), []string{a, b}); err == nil ||
		err.Error() != "Drop one file, one folder or one .zip at a time" {
		t.Errorf("two: %v", err)
	}
}

func TestGrantsFollowTheChosenPlace(t *testing.T) {
	secret := "<p>not chosen</p>"

	t.Run("a chosen link", func(t *testing.T) {
		f := newGrantFixture(t)
		link := f.link(f.write("real.html", "<p>x</p>"), "link.html")
		f.drop(link)
		f.taken(link)
	})
	t.Run("a link turned elsewhere", func(t *testing.T) {
		f := newGrantFixture(t)
		link := f.link(f.write("real.html", "<p>x</p>"), "link.html")
		f.drop(link)
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		f.link(f.write("secret.html", secret), "link.html")
		f.refused("bad path", link)
	})
	t.Run("a file that became a link", func(t *testing.T) {
		f := newGrantFixture(t)
		page := f.write("page.html", "<p>x</p>")
		f.pick(page)
		if err := os.Remove(page); err != nil {
			t.Fatal(err)
		}
		f.link(f.write("secret.html", secret), "page.html")
		f.refused("bad path", page)
		// Choosing it again is a new choice.
		f.pick(page)
		f.taken(page)
	})
	t.Run("a parent folder that became a link", func(t *testing.T) {
		f := newGrantFixture(t)
		page := f.write("site/index.html", "<p>x</p>")
		f.pick(page)
		f.write("elsewhere/index.html", secret)
		if err := os.RemoveAll(filepath.Dir(page)); err != nil {
			t.Fatal(err)
		}
		f.link(filepath.Join(f.dir, "elsewhere"), "site")
		f.refused("bad path", page)
		f.refused("bad path", filepath.Dir(page))
	})
	t.Run("saved again", func(t *testing.T) {
		f := newGrantFixture(t)
		page := f.write("page.md", "# Before")
		f.pick(page)
		// As editors save: a new file renamed over the old one.
		if err := os.Rename(f.write("page.md.tmp", "# After"), page); err != nil {
			t.Fatal(err)
		}
		if got := f.taken(page); got.Title != "After" {
			t.Errorf("%+v", got)
		}
	})
	t.Run("gone", func(t *testing.T) {
		f := newGrantFixture(t)
		page := f.write("page.html", "<p>x</p>")
		f.pick(page)
		if err := os.Remove(page); err != nil {
			t.Fatal(err)
		}
		f.refused("page.html could not be read", page)
	})
}
