package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"devtools/core/artifacts"
	"devtools/core/redact"
)

// OpenArtifactFunc finds where an artifact's tab goes: the address of the page
// of artifact id, or of one file of it when file is not empty, on the artifact's
// own origin. It returns artifacts.ErrBadID for an id that cannot be one,
// artifacts.ErrNotFound for an artifact that is not there (one in Trash is),
// and artifacts.ErrBadPath for a file that is not one of it.
type OpenArtifactFunc func(ctx context.Context, id, file string) (string, error)

// openArtifactPrefix is the route of the artifact tab: a page of the app can
// open it with no await, and the server then says where the artifact is.
const openArtifactPrefix = "/open/artifact/"

// handleOpen is GET /open/artifact/{id}[?file=<rel>]: a redirect to the
// artifact's own origin, which the page that asked cannot learn (R12). Only the
// app's own pages are the first request here: same-origin, or a typed address,
// with the cookie (WR4). A failure is shown in the tab that was opened.
func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	if !s.check(w, r, route{method: http.MethodGet, site: siteSameOrNone}) {
		return
	}
	noStore(w.Header())
	id, ok := strings.CutPrefix(r.URL.Path, openArtifactPrefix)
	if !ok || id == "" || strings.Contains(id, "/") || s.cfg.OpenArtifact == nil {
		http.NotFound(w, r)
		return
	}
	file, err := fileOf(r)
	if err != nil {
		writeOpenError(w, err)
		return
	}
	target, err := s.cfg.OpenArtifact(r.Context(), id, file)
	if err != nil {
		writeOpenError(w, err)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// fileOf is the one "file" parameter of the query, "" when there is none.
// Anything else in the query is not the app's.
func fileOf(r *http.Request) (string, error) {
	query := r.URL.Query()
	for name := range query {
		if name != "file" {
			return "", artifacts.ErrBadPath
		}
	}
	files := query["file"]
	if len(files) > 1 {
		return "", artifacts.ErrBadPath
	}
	if len(files) == 0 {
		return "", nil
	}
	return files[0], nil
}

func writeOpenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, artifacts.ErrBadID), errors.Is(err, artifacts.ErrBadPath):
		writePage(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, artifacts.ErrNotFound):
		writePage(w, http.StatusNotFound, err.Error())
	default:
		log.Printf("open artifact: %s", redact.String(err.Error()))
		writePage(w, http.StatusInternalServerError, "internal error")
	}
}
