package app

import (
	"errors"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// AppInfo describes the running app to its pages and does for them what only
// the app can: windows, links, the clipboard.
type AppInfo struct {
	deps    *Holder
	windows *Windows
}

// Info is what AppInfo.Get returns. Whether Claude Code can be run is not here:
// finding out may take seconds, so a page asks Insights.Status.
type Info struct {
	// FilesBase is the base URL of the artifact files.
	FilesBase string `json:"filesBase"`
	// ItemsDir is the folder holding one subfolder per artifact.
	ItemsDir string `json:"itemsDir"`
	// Platform is the operating system, as Go names it: darwin, windows or
	// linux.
	Platform string `json:"platform"`
	Version  string `json:"version"`
}

// NewAppInfo returns the service.
func NewAppInfo(deps *Holder, windows *Windows) *AppInfo {
	return &AppInfo{deps: deps, windows: windows}
}

// Get returns facts about this run of the app.
func (a *AppInfo) Get() (Info, error) {
	d, err := a.deps.Get()
	if err != nil {
		return Info{}, err
	}
	return Info{
		FilesBase: FilesBase(runtime.GOOS),
		ItemsDir:  filepath.Join(d.Config.ArtifactsDir, "items"),
		Platform:  runtime.GOOS,
		Version:   mygo.App.Version(),
	}, nil
}

// OpenWindow opens another app window at a route of the app.
func (a *AppInfo) OpenWindow(route string) error {
	if _, err := a.deps.Get(); err != nil {
		return err
	}
	return a.windows.Open(route)
}

// OpenExternal opens an http, https or mailto link with the system.
func (a *AppInfo) OpenExternal(url string) error {
	if !ExternalURL(url) {
		return errors.New("only http, https and mailto links can be opened")
	}
	return mygo.Shell.OpenExternal(url)
}

// CopyText puts text on the clipboard.
func (a *AppInfo) CopyText(text string) error {
	return mygo.Clipboard.Write(transfer.TextData(text))
}
