package app

import (
	"context"

	"ccviewer/internal/artifacts"
)

// Artifacts gives the pages the artifacts and their metadata. Their files are
// served on the artifact scheme, never through here, except the text of a
// Markdown artifact.
type Artifacts struct {
	deps *Holder
}

// NewArtifacts returns the service.
func NewArtifacts(deps *Holder) *Artifacts { return &Artifacts{deps: deps} }

// List returns the artifacts in use, their tags and how many are in Trash.
func (a *Artifacts) List(ctx context.Context) (artifacts.ArtifactList, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactList{}, err
	}
	return d.Artifacts.List(ctx)
}

// ListTrash returns the artifacts in Trash, the last moved there first.
func (a *Artifacts) ListTrash(ctx context.Context) ([]artifacts.Artifact, error) {
	d, err := a.deps.Get()
	if err != nil {
		return nil, err
	}
	return d.Artifacts.ListTrash(ctx)
}

// Get returns an artifact and its state: "ok", "trashed" or "not_found".
func (a *Artifacts) Get(ctx context.Context, id string) (artifacts.ArtifactView, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactView{}, err
	}
	return d.Artifacts.Get(ctx, id)
}

// Source returns the text of a Markdown artifact, cut when very long.
func (a *Artifacts) Source(ctx context.Context, id string) (artifacts.ArtifactSource, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactSource{}, err
	}
	return d.Artifacts.Source(ctx, id)
}

// Update changes the title, description or tags of an artifact and returns it.
func (a *Artifacts) Update(ctx context.Context, id string, patch artifacts.ArtifactPatch) (artifacts.Artifact, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.Artifact{}, err
	}
	return d.Artifacts.Update(ctx, id, patch)
}

// Trash moves an artifact to Trash and returns it.
func (a *Artifacts) Trash(ctx context.Context, id string) (artifacts.Artifact, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.Artifact{}, err
	}
	return d.Artifacts.Trash(ctx, id)
}

// Restore brings an artifact back from Trash and returns it.
func (a *Artifacts) Restore(ctx context.Context, id string) (artifacts.Artifact, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.Artifact{}, err
	}
	return d.Artifacts.Restore(ctx, id)
}

// Delete removes an artifact in Trash and its files for good.
func (a *Artifacts) Delete(ctx context.Context, id string) error {
	d, err := a.deps.Get()
	if err != nil {
		return err
	}
	return d.Artifacts.Delete(ctx, id)
}
