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
	"fmt"
	"io"
	"path/filepath"
	"sync/atomic"

	"devtools/core/artifactfs"
	"devtools/core/artifacts"
	"devtools/core/config"
	"devtools/core/devin"
	"devtools/core/insights"
	"devtools/core/projects"
	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/tsxvendor"
)

// The sources of sessions the app shows.
const (
	SourceClaude = "claude"
	SourceDevin  = "devin"
)

// SourceInfo names a source for the switcher of the pages.
type SourceInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SourcesInfo returns the sources, in the order the switcher shows them.
func SourcesInfo() []SourceInfo {
	return []SourceInfo{
		{ID: SourceClaude, Label: "Claude Code"},
		{ID: SourceDevin, Label: "Devin"},
	}
}

// Source is what one source of sessions has of its own: its database (what the
// user records about its sessions, their projects, tags and insights), its
// sessions and its insights service. Artifacts are shared, in the main store.
type Source struct {
	Name     string
	Store    *store.Store
	Sessions *sessions.Service
	Projects *projects.Service
	Insights *insights.Service
	// Devin is the database of the Devin CLI, for the Devin source only.
	Devin *devin.DB
}

// Deps is what the startup sequence prepares for the services. It does not
// change once published.
type Deps struct {
	Config config.Config
	// Sources holds one entry per source, by SourceClaude and SourceDevin.
	Sources map[string]*Source
	// Store is the app's own database: artifacts and the origin key. It is
	// also the database of the Claude Code source.
	Store     *store.Store
	Artifacts *artifacts.Service
	// Vendor is the TSX vendor bundle that passed the startup check.
	Vendor *tsxvendor.Bundle
	// OriginKey makes the origins of artifacts. No binding returns it.
	OriginKey artifactfs.OriginKey
	// Locks keeps other processes off the data this one uses, until closed.
	Locks io.Closer
}

// Source returns the source with the name.
func (d *Deps) Source(name string) (*Source, error) {
	s := d.Sources[name]
	if s == nil {
		return nil, fmt.Errorf("unknown source %q", name)
	}
	return s, nil
}

// Close stops the insight runs and closes the databases of every source, and
// the app's own. The locks are the caller's.
func (d *Deps) Close() error {
	var errs []error
	closed := map[*store.Store]bool{}
	for _, s := range d.Sources {
		if s.Insights != nil {
			s.Insights.Close()
		}
		if s.Devin != nil {
			if err := s.Devin.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if s.Store != nil && !closed[s.Store] {
			closed[s.Store] = true
			if err := s.Store.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if d.Store != nil && !closed[d.Store] {
		if err := d.Store.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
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

// source returns the source with the name of the published Deps.
func (h *Holder) source(name string) (*Source, error) {
	d, err := h.Get()
	if err != nil {
		return nil, err
	}
	return d.Source(name)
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
