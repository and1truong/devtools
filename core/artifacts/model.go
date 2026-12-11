// Package artifacts holds the artifacts the user keeps: their metadata in the
// database and their files in <dir>/items/<id>/ (docs/spec/09-artifacts.md,
// docs/plan/03-gap-decisions.md G9). The files of an artifact do not change
// once it exists; its title, description and tags do.
package artifacts

import "errors"

// The kinds of artifact.
const (
	KindHTML     = "html"
	KindMarkdown = "md"
	KindTSX      = "tsx"
)

// How an artifact was supplied.
const (
	SourceFile   = "file"
	SourceFolder = "folder"
	SourceZip    = "zip"
)

// The states Get reports.
const (
	StateOK       = "ok"
	StateTrashed  = "trashed"
	StateNotFound = "not_found"
)

// entryMarkdown is the entry file of a Markdown artifact.
const entryMarkdown = "index.md"

// The errors a page shows as they are.
var (
	ErrBadID       = errors.New("bad id")
	ErrNotFound    = errors.New("artifact not found")
	ErrInTrash     = errors.New("artifact is in Trash")
	ErrNotInTrash  = errors.New("artifact is not in Trash")
	ErrNotMarkdown = errors.New("source is only available for Markdown artifacts")

	ErrTitleRequired   = errors.New("title is required")
	ErrTitleLines      = errors.New("title must be one line")
	ErrTitleLong       = errors.New("title is too long (limit 200 characters)")
	ErrDescriptionLong = errors.New("description is too long (limit 2000 characters)")
	ErrTooManyTags     = errors.New("at most 30 tags")

	ErrNothingChosen    = errors.New("Choose a file, folder or zip to continue")
	ErrSeveralItems     = errors.New("Drop one file, one folder or one .zip at a time")
	ErrBadPath          = errors.New("bad path")
	ErrTooLarge         = errors.New("upload too large (limit 200 MB)")
	ErrTooManyFiles     = errors.New("too many files (limit 2000)")
	ErrFolderUnreadable = errors.New("The folder could not be read")
)

// Artifact is the record of one artifact. Times are in Unix milliseconds.
type Artifact struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Tags are sorted, never null.
	Tags []string `json:"tags"`
	Kind string   `json:"kind"`
	// Entry is the name of the entry file: index.html, index.md, index.tsx or
	// index.jsx.
	Entry  string `json:"entry"`
	Source string `json:"source"`
	// OriginName is the name of what was supplied.
	OriginName string `json:"originName"`
	// Size and Files cover the stored files.
	Size  int64 `json:"size"`
	Files int   `json:"files"`
	// MDPreview is there for Markdown only.
	MDPreview *MDPreview `json:"mdPreview,omitempty"`
	CreatedAt int64      `json:"createdAt"`
	UpdatedAt int64      `json:"updatedAt"`
	// DeletedAt is when the artifact was moved to Trash, left out otherwise.
	DeletedAt int64 `json:"deletedAt,omitempty"`
}

// ArtifactTag is a tag with the number of artifacts in use that have it.
type ArtifactTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ArtifactList is the artifacts in use, the newest first.
type ArtifactList struct {
	Artifacts []Artifact `json:"artifacts"`
	// Tags are those of the artifacts listed, the most used first.
	Tags       []ArtifactTag `json:"tags"`
	TrashCount int           `json:"trashCount"`
	// ItemsDir is the folder holding one subfolder per artifact.
	ItemsDir string `json:"itemsDir"`
	// TSXModules are the packages a TSX artifact may import.
	TSXModules []string `json:"tsxModules"`
}

// ArtifactView is one artifact as asked for by id. Artifact is there unless
// State is "not_found".
type ArtifactView struct {
	State    string    `json:"state"`
	Artifact *Artifact `json:"artifact,omitempty"`
	ItemsDir string    `json:"itemsDir"`
}

// ArtifactSource is the text of a Markdown artifact. Truncated marks a file too
// long to send whole.
type ArtifactSource struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// ArtifactPatch changes the metadata of an artifact. A field left out stays as
// it is.
type ArtifactPatch struct {
	Title       *string   `json:"title,omitempty"`
	Description *string   `json:"description,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
}

// ArtifactSourceFile is one script of a TSX upload.
type ArtifactSourceFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// ArtifactInspection is what an artifact made of a file, folder or zip would
// be.
type ArtifactInspection struct {
	Source string `json:"source"`
	// Name is the name of what was chosen.
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Entry string `json:"entry"`
	// Files are the first paths in order, 60 at most, the entry among them.
	Files []string `json:"files"`
	// FileCount and Size cover every file that would be stored.
	FileCount int   `json:"fileCount"`
	Size      int64 `json:"size"`
	// Notes tell of the choice of the entry and of what is left out.
	Notes []string `json:"notes"`
	// Sources are the scripts of a TSX upload, for the import warnings, empty
	// for other kinds. SourcesOmitted marks scripts too large to send.
	Sources        []ArtifactSourceFile `json:"sources"`
	SourcesOmitted bool                 `json:"sourcesOmitted"`
	// Title is what the create form starts with, "" when nothing says one.
	Title string `json:"title"`
	// PreviewHTML is the start of the entry of an HTML upload, 1 MiB at most,
	// "" for other kinds. It is untrusted: the page shows it only in a frame
	// that runs no script (docs/plan/04-security.md R4).
	PreviewHTML string `json:"previewHTML"`
	// MDPreview is there for Markdown only.
	MDPreview *MDPreview `json:"mdPreview,omitempty"`
	// TSXHead is the first lines of the entry of a TSX upload, "" for other
	// kinds.
	TSXHead string `json:"tsxHead"`
}

// ArtifactCreate asks for a new artifact. Paths holds the one file, folder or
// zip to make it of; every other field may be left empty.
type ArtifactCreate struct {
	Paths []string `json:"paths"`
	// Slug is the id the form asks for, used when it has the form of one.
	Slug        string   `json:"slug,omitempty"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// ArtifactCreated is a new artifact and what its creator should know: how its
// entry was chosen and what was left out.
type ArtifactCreated struct {
	Artifact Artifact `json:"artifact"`
	Notes    []string `json:"notes"`
}
