package services

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"

	"devtools/core/appcore"
	"devtools/core/artifactfs"
	"devtools/core/artifacts"
)

// Artifacts is ccweb's Artifacts service: the eleven methods that run on the
// server (docs/ccweb/01-architecture.md section 6, rows 35-46). PickFiles and
// OpenWindow run in the browser. A path to import is one an upload handed out
// (grants), never one the page names.
type Artifacts struct {
	deps   *appcore.Holder
	grants *appcore.PathGrants
	// release is told the paths of an artifact that was created, so that their
	// upload can go.
	release func(paths []string)
}

// NewArtifacts returns the service. release may be nil.
func NewArtifacts(deps *appcore.Holder, grants *appcore.PathGrants, release func(paths []string)) *Artifacts {
	return &Artifacts{deps: deps, grants: grants, release: release}
}

// checkPaths is what Inspect and Create ask of the paths of the page. Several
// items are refused, and none asked for, before any grant is looked at: a drop
// of several items uploads nothing, and its placeholders are no paths.
func (a *Artifacts) checkPaths(paths []string) ([]string, error) {
	switch {
	case len(paths) == 0:
		return nil, artifacts.ErrNothingChosen
	case len(paths) > 1:
		return nil, artifacts.ErrSeveralItems
	}
	return a.grants.Check(paths)
}

// Inspect says what artifact the file, folder or zip at the one path would
// make. The path must be one an upload returned, else "bad path".
func (a *Artifacts) Inspect(ctx context.Context, paths []string) (artifacts.ArtifactInspection, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactInspection{}, err
	}
	if paths, err = a.checkPaths(paths); err != nil {
		return artifacts.ArtifactInspection{}, err
	}
	return d.Artifacts.Inspect(ctx, paths)
}

// Create makes an artifact of a file, folder or zip and returns it. Its path
// must be one Inspect would take. Once the artifact exists the upload is of no
// use and is removed.
func (a *Artifacts) Create(ctx context.Context, req artifacts.ArtifactCreate) (artifacts.ArtifactCreated, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactCreated{}, err
	}
	if req.Paths, err = a.checkPaths(req.Paths); err != nil {
		return artifacts.ArtifactCreated{}, err
	}
	created, err := d.Artifacts.Create(ctx, req)
	if err == nil && a.release != nil {
		a.release(req.Paths)
	}
	return created, err
}

// Release tells that the page no longer wants what it chose at the paths (it
// chose something else, cleared the choice or left the form): the upload is
// removed and its path granted no more, at once, instead of after the grace
// time. It answers the same for every path: one that is not an upload's, or
// was released already, is ignored, and nothing says which it was.
func (a *Artifacts) Release(ctx context.Context, paths []string) error {
	if a.release != nil {
		a.release(paths)
	}
	return nil
}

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

// ArtifactTabs finds where the tab of an artifact goes. It is not a bound
// service: /open/artifact is its one caller (server.OpenArtifactFunc).
type ArtifactTabs struct {
	deps *appcore.Holder
	port int
}

// NewArtifactTabs returns it, for the port of the app.
func NewArtifactTabs(deps *appcore.Holder, port int) *ArtifactTabs {
	return &ArtifactTabs{deps: deps, port: port}
}

// URL is the address of the page of an artifact, in use or in Trash, or of one
// file of it when file is not empty, on its own origin. What is not an id, not
// an artifact, or not a file of it is artifacts.ErrBadID, ErrNotFound or
// ErrBadPath; the rule for the file is ccviewer's (appcore.ArtifactFile).
func (t *ArtifactTabs) URL(ctx context.Context, id, file string) (string, error) {
	d, err := t.deps.Get()
	if err != nil {
		return "", err
	}
	if !artifactfs.ValidID(id) {
		return "", artifacts.ErrBadID
	}
	view, err := d.Artifacts.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if view.Artifact == nil {
		return "", artifacts.ErrNotFound
	}
	rel, err := appcore.ArtifactFile(filepath.Join(d.Config.ArtifactsDir, "items"), id, file)
	if err != nil {
		return "", err
	}
	page := ArtifactURL(d.OriginKey, t.port, id)
	if rel == "" {
		return page, nil
	}
	// Every segment is escaped, so a name cannot start a query or a fragment.
	segments := strings.Split(rel, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return page + strings.Join(segments, "/"), nil
}
