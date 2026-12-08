// Package app holds the bound services, thin facades over the other internal
// packages.
//
// Services are bound before App.Run, when no I/O is allowed, so they reach
// what startup prepares through a Holder.
package app

import (
	"errors"
	"io"
	"sync/atomic"

	"ccviewer/internal/artifacts"
	"ccviewer/internal/config"
	"ccviewer/internal/insights"
	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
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
