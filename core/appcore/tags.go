package appcore

import (
	"context"

	"devtools/core/projects"
)

// Tags gives the pages the session tags of one source of sessions.
type Tags struct {
	deps *Holder
}

// NewTags returns the service.
func NewTags(deps *Holder) *Tags { return &Tags{deps: deps} }

// SetSessionTags replaces the tags of the session with the id and returns them
// as stored.
func (t *Tags) SetSessionTags(ctx context.Context, source, id string, tags []string) (projects.SessionTags, error) {
	src, err := t.deps.source(source)
	if err != nil {
		return projects.SessionTags{}, err
	}
	return src.Projects.SetSessionTags(ctx, id, tags)
}

// List returns the tags of the listed sessions of the source, the most used
// first.
func (t *Tags) List(ctx context.Context, source string) ([]projects.TagCount, error) {
	src, err := t.deps.source(source)
	if err != nil {
		return nil, err
	}
	return src.Projects.Tags(ctx)
}

// Rename renames a tag everywhere, merging it into an existing one.
func (t *Tags) Rename(ctx context.Context, source, name, newName string) (projects.TagName, error) {
	src, err := t.deps.source(source)
	if err != nil {
		return projects.TagName{}, err
	}
	return src.Projects.RenameTag(ctx, name, newName)
}
