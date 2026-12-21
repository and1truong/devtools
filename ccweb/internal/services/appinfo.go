package services

import (
	"errors"
	"path/filepath"
	"runtime"

	"devtools/core/appcore"
	"devtools/core/artifactfs"
)

// Version is ccweb's own version, what AppInfo.Get reports.
const Version = "0.1.0"

// URLOpener opens a link with the system; macos.Opener is the real one.
type URLOpener interface {
	Open(url string) error
}

// AppInfo describes the running app to its pages and opens links. CopyText and
// OpenWindow run in the browser (docs/ccweb/01-architecture.md section 6), so
// they are not here.
type AppInfo struct {
	deps   *appcore.Holder
	port   int
	opener URLOpener
}

// Info is what AppInfo.Get returns, in the shape of ccviewer's. The address of
// an artifact is not here: each has its own origin, which ArtifactURL gives.
type Info struct {
	// ItemsDir is the folder holding one subfolder per artifact.
	ItemsDir string `json:"itemsDir"`
	// Platform is the operating system, as Go names it.
	Platform string `json:"platform"`
	Version  string `json:"version"`
	// Sources are the sources of sessions the switcher offers.
	Sources []appcore.SourceInfo `json:"sources"`
}

// NewAppInfo returns the service. port is the port of the app, which the
// origins of artifacts share.
func NewAppInfo(deps *appcore.Holder, port int, opener URLOpener) *AppInfo {
	return &AppInfo{deps: deps, port: port, opener: opener}
}

// Get returns facts about this run of the app.
func (a *AppInfo) Get() (Info, error) {
	d, err := a.deps.Get()
	if err != nil {
		return Info{}, err
	}
	return Info{
		ItemsDir: filepath.Join(d.Config.ArtifactsDir, "items"),
		Platform: runtime.GOOS,
		Version:  Version,
		Sources:  appcore.SourcesInfo(),
	}, nil
}

// ArtifactURL returns the address of the page of an artifact, on the origin of
// its own, which ends with a slash: the files of the artifact are below it.
func (a *AppInfo) ArtifactURL(id string) (string, error) {
	if !artifactfs.ValidID(id) {
		return "", errors.New("bad id")
	}
	d, err := a.deps.Get()
	if err != nil {
		return "", err
	}
	return ArtifactURL(d.OriginKey, a.port, id), nil
}

// ArtifactURLs returns the addresses of several artifacts by id.
func (a *AppInfo) ArtifactURLs(ids []string) (map[string]string, error) {
	urls := make(map[string]string, len(ids))
	for _, id := range ids {
		url, err := a.ArtifactURL(id)
		if err != nil {
			return nil, err
		}
		urls[id] = url
	}
	return urls, nil
}

// OpenExternal opens an http, https or mailto link with the system. The app's
// own pages call it for a link the user follows; it asks nothing, as
// ccviewer's does (docs/ccweb/00-overview.md D4).
func (a *AppInfo) OpenExternal(url string) error {
	if !appcore.ExternalURL(url) {
		return errors.New("only http, https and mailto links can be opened")
	}
	return a.opener.Open(url)
}
