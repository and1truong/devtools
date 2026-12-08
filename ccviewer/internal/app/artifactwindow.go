package app

// The window of one artifact (docs/plan/04-security.md R5). Its page is the
// artifact itself, the top-level page of a custom scheme, which MyGo would
// trust (M4): PageOptions.Untrusted takes that away, so it calls nothing of the
// app. It goes nowhere but its own artifact; links and downloads are asked
// about as in the app's windows (R3, R11, R13). Its title is the app's, so that
// it cannot pass for another window.

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
)

// AllowArtifactNavigation reports whether the main frame of the window of the
// artifact id may go to rawURL: only to a file of that artifact, on its own
// origin.
func AllowArtifactNavigation(goos string, key artifactfs.OriginKey, id, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil || u.Opaque != "" {
		return false
	}
	// MyGo reports the pages of a scheme by its own URL on Windows too.
	origin := u.Scheme + "://" + u.Host
	if origin != ArtifactOrigin("", key, id) && origin != ArtifactOrigin(goos, key, id) {
		return false
	}
	// Path is decoded, so an encoded ".." is one here.
	rest, ok := strings.CutPrefix(u.Path, "/a/"+id+"/")
	return ok && !slices.ContainsFunc(strings.Split(rest, "/"), func(s string) bool { return s == "." || s == ".." })
}

// artifactFile checks a path a page gives for a file of the artifact id, below
// items, and returns it cleaned: relative, with "/", ending in "/" for a folder,
// which stands for its index.html. "" is the page of the artifact itself.
// Anything that is not a file of that artifact is artifacts.ErrBadPath. The id
// must be valid.
func artifactFile(items, id, rel string) (string, error) {
	if rel == "" {
		return "", nil
	}
	file := path.Clean(rel)
	// Localize refuses what leads out of the folder: "..", an absolute path, a
	// NUL and what the system would not read as a plain relative path. No file
	// of an artifact has a backslash (spec 09 line 35).
	name, err := filepath.Localize(file)
	if err != nil || file == "." || strings.Contains(rel, `\`) {
		return "", artifacts.ErrBadPath
	}
	if strings.HasSuffix(rel, "/") {
		file += "/"
		name = filepath.Join(name, "index.html")
	}
	// As the scheme opens it: os.Root refuses what leads outside it, symlinks
	// included, first for <id> inside items, then for the file inside <id>.
	root, err := os.OpenRoot(items)
	if err != nil {
		return "", artifacts.ErrBadPath
	}
	defer root.Close()
	item, err := root.OpenRoot(id)
	if err != nil {
		return "", artifacts.ErrBadPath
	}
	defer item.Close()
	if info, err := item.Stat(name); err != nil || !info.Mode().IsRegular() {
		return "", artifacts.ErrBadPath
	}
	return file, nil
}

// artifactFileURL is the address of a file of an artifact as artifactFile
// returned it. Every segment is escaped, so a name cannot start a query or a
// fragment.
func artifactFileURL(goos string, key artifactfs.OriginKey, id, file string) string {
	segments := strings.Split(file, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return ArtifactURL(goos, key, id) + strings.Join(segments, "/")
}

// guardArtifactNavigation keeps the main frame on the artifact. A link or a
// script that would take it to the web or to a mail address asks about that
// address instead (R13). MyGo does not call this for frames inside the page.
func guardArtifactNavigation(goos string, key artifactfs.OriginKey, id string, parent *mygo.Window, p prompter, g *gate) func(*mygo.NavigateEvent) {
	return func(e *mygo.NavigateEvent) {
		allowed := AllowArtifactNavigation(goos, key, id, e.URL)
		observePolicy("navigate-artifact", e.URL, allowed)
		if allowed {
			return
		}
		e.PreventDefault()
		askLink(parent, p, g, e.URL)
	}
}

// artifactTitle is the title of the window of an artifact, by its stored title
// (R5).
func artifactTitle(stored string) string { return stored + " — Artifact" }

// keepTitle refuses the title the page gives itself (R5).
func keepTitle(e *mygo.TitleEvent) { e.PreventDefault() }

// artifactOptions are those of the window of an artifact. No preload script and
// no origin trusted besides: it is somebody else's page.
func (ws *Windows) artifactOptions(title string) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:     artifactTitle(title),
		Width:     1100,
		Height:    800,
		MinWidth:  320,
		MinHeight: 240,
		// The session of the app's windows, so that a run with its own data
		// directory keeps the storage of artifacts to itself too.
		Page: mygo.PageOptions{Untrusted: true, Session: ws.session, BackgroundThrottling: e2eThrottling},
	}
}

// OpenArtifact opens the window of an artifact, with its stored title, at a
// file artifactFile returned, "" for the page of the artifact. It is not an app
// window: Focus leaves it alone.
func (ws *Windows) OpenArtifact(key artifactfs.OriginKey, id, title, file string) error {
	if !artifactfs.ValidID(id) {
		return artifacts.ErrBadID
	}
	// LoadURL passes by OnWillNavigate: the same rule is asked here.
	target := artifactFileURL(runtime.GOOS, key, id, file)
	if !AllowArtifactNavigation(runtime.GOOS, key, id, target) {
		return artifacts.ErrBadPath
	}
	w := mygo.NewWindow(ws.artifactOptions(title))
	page := w.Page()
	page.OnPageTitleUpdated(keepTitle)
	// One question about a link at a time, however the page asked for it.
	links := newGate()
	page.OnWillNavigate(guardArtifactNavigation(runtime.GOOS, key, id, w, ws.prompts, links))
	page.SetWindowOpenHandler(openHandler(w, ws.prompts, links))
	page.OnWillDownload(downloadHandler(w, ws.prompts, newGate()))
	return page.LoadURL(target)
}
