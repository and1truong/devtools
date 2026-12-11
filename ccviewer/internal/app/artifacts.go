package app

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
	"devtools/core/artifactfs"
	"devtools/core/artifacts"
)

// Artifacts gives the pages the artifacts and their metadata. Their files are
// served on the artifact scheme, never through here, except the text of a
// Markdown artifact.
type Artifacts struct {
	deps *appcore.Holder
	// open shows the system's dialog to choose files.
	open func(mygo.OpenDialogOptions) ([]string, error)
	// show opens the window of an artifact.
	show func(key artifactfs.OriginKey, id, title, file string) error
	// grants are the paths that may be imported: those of PickFiles and of
	// drops on the app's windows.
	grants *appcore.PathGrants
}

// NewArtifacts returns the service.
func NewArtifacts(deps *appcore.Holder, windows *Windows) *Artifacts {
	return &Artifacts{deps: deps, open: mygo.Dialog.Open, show: windows.OpenArtifact, grants: windows.grants}
}

// OpenWindow shows an artifact, in use or in Trash, in a window of its own that
// calls nothing of the app. One relPath opens that file of the artifact instead
// of its page; what is not a file of it is "bad path".
func (a *Artifacts) OpenWindow(ctx context.Context, id string, relPath ...string) error {
	d, err := a.deps.Get()
	if err != nil {
		return err
	}
	if !artifactfs.ValidID(id) {
		return artifacts.ErrBadID
	}
	view, err := d.Artifacts.Get(ctx, id)
	if err != nil {
		return err
	}
	if view.Artifact == nil {
		return artifacts.ErrNotFound
	}
	file := ""
	switch len(relPath) {
	case 0:
	case 1:
		if file, err = appcore.ArtifactFile(filepath.Join(d.Config.ArtifactsDir, "items"), id, relPath[0]); err != nil {
			return err
		}
	default:
		return artifacts.ErrBadPath
	}
	return a.show(d.OriginKey, id, view.Artifact.Title, file)
}

// pickOptions are the dialog of a mode: "file" or "folder".
func pickOptions(mode string) (mygo.OpenDialogOptions, error) {
	switch mode {
	case "file":
		return mygo.OpenDialogOptions{Filters: []mygo.FileFilter{{
			Name:       "Artifacts",
			Extensions: []string{"html", "htm", "md", "tsx", "jsx", "zip"},
		}}}, nil
	case "folder":
		return mygo.OpenDialogOptions{Directory: true}, nil
	}
	return mygo.OpenDialogOptions{}, errors.New("bad mode")
}

// PickFiles asks the user for a file or a folder, by mode, and returns its path,
// or nothing when the user cancels.
func (a *Artifacts) PickFiles(ctx context.Context, mode string) ([]string, error) {
	options, err := pickOptions(mode)
	if err != nil {
		return nil, err
	}
	options.Parent = mygo.CallerWindow(ctx)
	paths, err := a.open(options)
	if err != nil {
		return nil, err
	}
	a.grants.Add(paths)
	return append([]string{}, paths...), nil
}

// Inspect says what artifact the file, folder or zip at the one path would make.
// The path must be one PickFiles returned or one dropped on a window of the app,
// else "bad path".
func (a *Artifacts) Inspect(ctx context.Context, paths []string) (artifacts.ArtifactInspection, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactInspection{}, err
	}
	if paths, err = a.grants.Check(paths); err != nil {
		return artifacts.ArtifactInspection{}, err
	}
	return d.Artifacts.Inspect(ctx, paths)
}

// Create makes an artifact of a file, folder or zip and returns it. Its path
// must be one Inspect would take.
func (a *Artifacts) Create(ctx context.Context, req artifacts.ArtifactCreate) (artifacts.ArtifactCreated, error) {
	d, err := a.deps.Get()
	if err != nil {
		return artifacts.ArtifactCreated{}, err
	}
	if req.Paths, err = a.grants.Check(req.Paths); err != nil {
		return artifacts.ArtifactCreated{}, err
	}
	return d.Artifacts.Create(ctx, req)
}

// Release tells that the page no longer wants what it chose at the paths (it
// chose something else, cleared the choice or left the form). The app holds
// nothing of a choice but the grant of a path that is the user's own file or
// folder: there is nothing to give back.
func (a *Artifacts) Release(ctx context.Context, paths []string) error {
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
