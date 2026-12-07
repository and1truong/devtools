package app

import (
	"context"

	"ccviewer/internal/projects"
)

// Tags gives the pages the session tags.
type Tags struct {
	deps *Holder
}

// NewTags returns the service.
func NewTags(deps *Holder) *Tags { return &Tags{deps: deps} }

// SetSessionTags replaces the tags of the session with the id and returns them
// as stored.
func (t *Tags) SetSessionTags(ctx context.Context, id string, tags []string) (projects.SessionTags, error) {
	d, err := t.deps.Get()
	if err != nil {
		return projects.SessionTags{}, err
	}
	return d.Projects.SetSessionTags(ctx, id, tags)
}

// List returns the tags of the listed sessions, the most used first.
func (t *Tags) List(ctx context.Context) ([]projects.TagCount, error) {
	d, err := t.deps.Get()
	if err != nil {
		return nil, err
	}
	return d.Projects.Tags(ctx)
}

// Rename renames a tag everywhere, merging it into an existing one.
func (t *Tags) Rename(ctx context.Context, name, newName string) (projects.TagName, error) {
	d, err := t.deps.Get()
	if err != nil {
		return projects.TagName{}, err
	}
	return d.Projects.RenameTag(ctx, name, newName)
}
