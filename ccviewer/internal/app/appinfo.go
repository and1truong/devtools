package app

import (
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

// AppInfo describes the running app to its pages.
type AppInfo struct {
	deps *Holder
}

// Info is what AppInfo.Get returns.
type Info struct {
	// ItemsDir is the folder holding one subfolder per artifact.
	ItemsDir string `json:"itemsDir"`
	// Platform is the operating system, as Go names it: darwin, windows or
	// linux.
	Platform string `json:"platform"`
	Version  string `json:"version"`
}

// NewAppInfo returns the service.
func NewAppInfo(deps *Holder) *AppInfo { return &AppInfo{deps: deps} }

// Get returns facts about this run of the app.
func (a *AppInfo) Get() (Info, error) {
	d, err := a.deps.Get()
	if err != nil {
		return Info{}, err
	}
	return Info{
		ItemsDir: filepath.Join(d.Config.ArtifactsDir, "items"),
		Platform: runtime.GOOS,
		Version:  mygo.App.Version(),
	}, nil
}
