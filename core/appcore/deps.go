// Package appcore holds what ccviewer and ccweb share above the pure packages:
// the dependencies the startup sequence prepares (Prepare), the services that
// facade them, and the rules about paths and links they both apply. It does not
// import MyGo and opens no listener.
//
// Services are created before the app runs, when no I/O is allowed, so they
// reach what startup prepares through a Holder.
package appcore

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync/atomic"

	"devtools/core/artifactfs"
	"devtools/core/artifacts"
	"devtools/core/config"
	"devtools/core/insights"
	"devtools/core/projects"
	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/tsxvendor"
)

// Deps is what the startup sequence prepares for the services. It does not
// change once published.
type Deps struct {
	Config    config.Config
	Store     *store.Store
	Sessions  *sessions.Service
	Projects  *projects.Service // projects and session tags
	Insights  *insights.Service
	Artifacts *artifacts.Service
	// Vendor is the TSX vendor bundle that passed the startup check.
	Vendor *tsxvendor.Bundle
	// OriginKey makes the origins of artifacts. No binding returns it.
	OriginKey artifactfs.OriginKey
	// Locks keeps other processes off the data this one uses, until closed.
	Locks io.Closer
}

// Holder hands Deps from the startup sequence to the services. Its zero value
// is ready to use.
type Holder struct {
	deps atomic.Pointer[Deps]
}

// Publish makes the services live.
func (h *Holder) Publish(d *Deps) { h.deps.Store(d) }

// Get returns the published Deps, or the error "starting" before that. Windows
// open after Publish, so a page does not see the error in practice.
func (h *Holder) Get() (*Deps, error) {
	if d := h.deps.Load(); d != nil {
		return d, nil
	}
	return nil, errors.New("starting")
}

// ArtifactSource is what the artifact scheme serves from. It reports false
// until startup is done.
func (h *Holder) ArtifactSource() (artifactfs.Source, bool) {
	d, err := h.Get()
	if err != nil {
		return artifactfs.Source{}, false
	}
	return artifactfs.Source{
		Items:  filepath.Join(d.Config.ArtifactsDir, "items"),
		Vendor: d.Vendor,
		Key:    d.OriginKey,
		Find: func(ctx context.Context, id string) (artifactfs.Record, bool, error) {
			// An artifact in Trash is found too (spec 09 line 95).
			view, err := d.Artifacts.Get(ctx, id)
			if err != nil || view.Artifact == nil {
				return artifactfs.Record{}, false, err
			}
			a := view.Artifact
			return artifactfs.Record{Title: a.Title, Entry: a.Entry, TSX: a.Kind == artifacts.KindTSX}, true, nil
		},
	}, true
}
