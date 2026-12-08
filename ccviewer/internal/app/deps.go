// Package app holds the bound services, thin facades over the other internal
// packages.
//
// Services are bound before App.Run, when no I/O is allowed, so they reach
// what startup prepares through a Holder.
package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync/atomic"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
	"ccviewer/internal/config"
	"ccviewer/internal/insights"
	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
	"ccviewer/internal/tsxvendor"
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
