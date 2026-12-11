package server

// Uploads (docs/ccweb/01-architecture.md section 8, WR11): the browser sends the
// one file, folder or zip the user chose, and the server writes it under
// <data>/uploads/<random>/, where the import takes it by path. Everything in
// the request is hostile: names, sizes, counts and order. Nothing is written
// before the manifest is validated, and the path is granted only when the whole
// upload is in place.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"devtools/core/appcore"
	"devtools/core/artifacts"
	"devtools/core/redact"

	"ccweb/internal/rpc"
)

// The bounds of WR11. The file and byte limits are the import's own.
const (
	// maxUploadBytes and maxUploadFiles are the import's limits
	// (core/artifacts/import.go); they are checked here first, on the manifest.
	maxUploadBytes = 200 << 20
	maxUploadFiles = 2000
	maxUploadDirs  = 2000
	// maxManifest is the manifest at its worst: every file and every directory
	// with a path of maxPathBytes, plus 64 bytes of JSON around each (quotes,
	// comma, "path", "size" and the size). About 16.3 MiB. A browser writes
	// ASCII and UTF-8 as they are; a manifest that escapes them is refused.
	maxManifest = (maxUploadFiles + maxUploadDirs) * (maxPathBytes + 64)
	// maxPartOverhead is what a part costs besides its content: boundary and
	// headers (about 200 bytes), with room to spare.
	maxPartOverhead = 1 << 10

	maxSegmentBytes = 255
	maxSegments     = 64
	maxPathBytes    = 4096

	// maxKeptUploads is how many upload directories exist at a time.
	maxKeptUploads = 4
	// uploadTTL is how long one is kept when nothing imports it.
	uploadTTL = time.Hour
	// uploadGrace is how long a whole upload is safe from being dropped to make
	// room for a new one: time for the Inspect and the Create that follow it.
	uploadGrace = 5 * time.Minute
)

// maxUploadBody is the whole request at its worst: the files at their limit,
// the manifest at its limit and the framing of every part, so that no upload
// that is valid by the manifest's rules is cut off by the body's. A variable
// only so that a test can lower it.
var maxUploadBody int64 = maxUploadBytes + maxManifest + (maxUploadFiles+1)*maxPartOverhead

// manifest is the first part of an upload.
type manifest struct {
	Root  string         `json:"root"`
	Kind  string         `json:"kind"`
	Files []manifestFile `json:"files"`
	Dirs  []string       `json:"dirs"`
}

type manifestFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// uploadError is a refusal the browser is told about.
type uploadError struct {
	status int
	msg    string
}

func (e *uploadError) Error() string { return e.msg }

func refused(format string, args ...any) error {
	return &uploadError{http.StatusBadRequest, redact.String(fmt.Sprintf(format, args...))}
}

// shown is a name as an error shows it: no control or format characters, 120
// characters at most.
func shown(p string) string {
	p = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(p, "�"))
	if r := []rune(p); len(r) > 120 {
		p = string(r[:120]) + "…"
	}
	return p
}

// validSegment reports whether s may be one name of an uploaded path: no
// control character, and no format character (Unicode category Cf: the
// bidirectional overrides and isolates, zero-width space, joiner and non-joiner,
// the byte order mark, the soft hyphen), which make a name read as another one
// or not be seen at all.
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > maxSegmentBytes || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == '/' || r == '\\' || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// validPath reports whether p is a relative path of valid segments.
func validPath(p string) bool {
	if p == "" || len(p) > maxPathBytes || !utf8.ValidString(p) {
		return false
	}
	segments := strings.Split(p, "/")
	if len(segments) > maxSegments {
		return false
	}
	for _, s := range segments {
		if !validSegment(s) {
			return false
		}
	}
	return true
}

// parseManifest decodes and validates the manifest, before anything is written.
func parseManifest(raw []byte) (*manifest, error) {
	if !utf8.Valid(raw) {
		return nil, refused("the manifest is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m manifest
	if err := dec.Decode(&m); err != nil {
		return nil, refused("the manifest is not valid")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, refused("the manifest is not valid")
	}
	if !validSegment(m.Root) {
		return nil, refused("unsafe path in upload: %s", shown(m.Root))
	}
	if len(m.Files) > maxUploadFiles {
		return nil, &uploadError{http.StatusRequestEntityTooLarge, artifacts.ErrTooManyFiles.Error()}
	}
	if len(m.Dirs) > maxUploadDirs {
		return nil, &uploadError{http.StatusRequestEntityTooLarge, artifacts.ErrTooManyFiles.Error()}
	}
	var total int64
	for _, f := range m.Files {
		if f.Size < 0 || f.Size > maxUploadBytes {
			return nil, &uploadError{http.StatusRequestEntityTooLarge, artifacts.ErrTooLarge.Error()}
		}
		// At most 2000 sizes of at most 200 MiB: no overflow.
		if total += f.Size; total > maxUploadBytes {
			return nil, &uploadError{http.StatusRequestEntityTooLarge, artifacts.ErrTooLarge.Error()}
		}
	}
	switch m.Kind {
	case "file":
		if len(m.Files) != 1 || m.Files[0].Path != m.Root || len(m.Dirs) != 0 {
			return nil, refused("a file upload holds exactly one file, named as its root")
		}
	case "folder":
	default:
		return nil, refused("the manifest is not valid")
	}
	// Neither a file nor a directory may have the name of another file, and no
	// name is listed twice.
	isFile, isDir, listed := map[string]bool{}, map[string]bool{}, map[string]bool{}
	mark := func(p string) error {
		for i := range len(p) {
			if p[i] != '/' {
				continue
			}
			if isFile[p[:i]] {
				return refused("duplicate path in upload: %s", shown(p))
			}
			isDir[p[:i]] = true
		}
		return nil
	}
	for _, f := range m.Files {
		if !validPath(f.Path) {
			return nil, refused("unsafe path in upload: %s", shown(f.Path))
		}
		if isFile[f.Path] || isDir[f.Path] {
			return nil, refused("duplicate path in upload: %s", shown(f.Path))
		}
		isFile[f.Path] = true
		if err := mark(f.Path); err != nil {
			return nil, err
		}
	}
	for _, d := range m.Dirs {
		if !validPath(d) {
			return nil, refused("unsafe path in upload: %s", shown(d))
		}
		if listed[d] || isFile[d] {
			return nil, refused("duplicate path in upload: %s", shown(d))
		}
		listed[d] = true
		isDir[d] = true
		if err := mark(d); err != nil {
			return nil, err
		}
	}
	return &m, nil
}

// kept is one upload directory.
type kept struct {
	dir string
	// granted is the path the browser was handed, "" until the upload is whole.
	granted string
	// at is when it began; doneAt, when it was granted. Both are under Uploads.mu.
	at     time.Time
	doneAt time.Time
}

// Uploads is where uploaded files wait for the import, and the paths granted to
// it. At most four directories exist at a time; one that nothing imports goes
// after an hour, or earlier (after five minutes) when a new upload needs its
// place.
type Uploads struct {
	dir    string
	grants *appcore.PathGrants
	now    func() time.Time

	mu   sync.Mutex
	list []*kept // oldest first
}

// NewUploads returns the uploads of the directory dir, which exists. grants is
// what Artifacts.Inspect and Create check their paths against.
func NewUploads(dir string, grants *appcore.PathGrants, now func() time.Time) *Uploads {
	return &Uploads{dir: dir, grants: grants, now: now}
}

// errBusy is what an upload is told when all four places are taken by uploads
// that are running or that the browser has only just received.
var errBusy = &uploadError{http.StatusTooManyRequests, "Too many uploads at once; wait a moment and try again"}

// begin makes the directory of a new upload, first making room for it. Room is
// made by dropping an upload that is whole and that has been waiting for at
// least uploadGrace, oldest first: never one that is still being written, and
// never one the browser may be about to Inspect or Create (it would turn a
// working import into "bad path"). When all four places are held by such
// uploads the new one is refused. The place is reserved before the directory
// is made, so that concurrent uploads cannot exceed the cap.
func (u *Uploads) begin() (*kept, error) {
	var name [8]byte
	if _, err := rand.Read(name[:]); err != nil {
		return nil, err
	}
	now := u.now()
	k := &kept{dir: filepath.Join(u.dir, hex.EncodeToString(name[:])), at: now}
	var gone []*kept
	u.mu.Lock()
	gone = append(gone, u.expiredLocked()...)
	for len(u.list) >= maxKeptUploads {
		i := slices.IndexFunc(u.list, func(x *kept) bool { return x.granted != "" && now.Sub(x.doneAt) >= uploadGrace })
		if i < 0 {
			u.mu.Unlock()
			u.remove(gone)
			return nil, errBusy
		}
		gone = append(gone, u.list[i])
		u.list = slices.Delete(u.list, i, i+1)
	}
	u.list = append(u.list, k)
	u.mu.Unlock()
	u.remove(gone)

	if err := os.Mkdir(k.dir, 0o700); err != nil {
		u.mu.Lock()
		u.list = removeKept(u.list, k)
		u.mu.Unlock()
		return nil, err
	}
	return k, nil
}

// expiredLocked takes the uploads older than uploadTTL off the list.
func (u *Uploads) expiredLocked() []*kept {
	var gone []*kept
	rest := u.list[:0]
	for _, k := range u.list {
		if u.now().Sub(k.at) > uploadTTL {
			gone = append(gone, k)
		} else {
			rest = append(rest, k)
		}
	}
	u.list = rest
	return gone
}

// remove deletes the directories and takes their paths back.
func (u *Uploads) remove(gone []*kept) {
	for _, k := range gone {
		// finish sets granted under the lock.
		u.mu.Lock()
		granted := k.granted
		u.mu.Unlock()
		if granted != "" {
			u.grants.Revoke([]string{granted})
		}
		if err := os.RemoveAll(k.dir); err != nil {
			log.Printf("upload: removing a directory: %s", redact.String(err.Error()))
		}
	}
}

// forget removes one upload that did not succeed.
func (u *Uploads) forget(k *kept) {
	u.mu.Lock()
	u.list = removeKept(u.list, k)
	u.mu.Unlock()
	u.remove([]*kept{k})
}

func removeKept(list []*kept, k *kept) []*kept {
	out := list[:0]
	for _, x := range list {
		if x != k {
			out = append(out, x)
		}
	}
	return out
}

// finish grants the path and keeps the directory until it is imported.
func (u *Uploads) finish(k *kept, granted string) {
	u.grants.Add([]string{granted})
	u.mu.Lock()
	k.granted = granted
	k.doneAt = u.now()
	u.mu.Unlock()
}

// Release is what Artifacts.Create calls once an artifact exists: the upload it
// came from is no longer needed, and its path is granted no more. A path that is
// not an upload's is ignored.
func (u *Uploads) Release(paths []string) {
	var gone []*kept
	u.mu.Lock()
	for _, p := range paths {
		p = filepath.Clean(p)
		for _, k := range u.list {
			if k.granted != "" && k.granted == p {
				gone = append(gone, k)
			}
		}
	}
	for _, k := range gone {
		u.list = removeKept(u.list, k)
	}
	u.mu.Unlock()
	u.remove(gone)
}

// Sweep removes the uploads that nothing imported within the hour.
func (u *Uploads) Sweep() {
	u.mu.Lock()
	gone := u.expiredLocked()
	u.mu.Unlock()
	u.remove(gone)
}

// SweepEvery sweeps at the interval until ctx is done.
func (u *Uploads) SweepEvery(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			u.Sweep()
		}
	}
}

// Count is how many upload directories are kept.
func (u *Uploads) Count() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.list)
}

// handleUpload is POST /upload.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	rt := route{method: http.MethodPost, api: true, site: siteSameOrigin, contentType: "multipart/form-data"}
	if !s.check(w, r, rt) {
		return
	}
	noStore(w.Header())
	if s.cfg.Uploads == nil {
		rpc.WriteError(w, http.StatusNotFound, "not available")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBody)
	granted, err := s.cfg.Uploads.receive(r)
	if err != nil {
		var refusal *uploadError
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &refusal):
			rpc.WriteError(w, refusal.status, refusal.msg)
		case errors.As(err, &tooBig):
			rpc.WriteError(w, http.StatusRequestEntityTooLarge, artifacts.ErrTooLarge.Error())
		default:
			log.Printf("upload: %s", redact.String(err.Error()))
			rpc.WriteError(w, http.StatusInternalServerError, "The upload could not be stored")
		}
		return
	}
	body, err := rpc.Marshal(struct {
		Path string `json:"path"`
	}{granted})
	if err != nil {
		rpc.WriteError(w, http.StatusInternalServerError, "error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

// cutOff is what a request that ends early or is malformed is told.
func cutOff(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return err
	}
	return refused("the upload was cut off or is malformed")
}

// receive reads the whole upload, writes it and returns the path to import.
func (u *Uploads) receive(r *http.Request) (granted string, err error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", refused("the upload is not multipart/form-data")
	}
	part, err := mr.NextPart()
	if err != nil {
		return "", cutOff(err)
	}
	if part.FormName() != "manifest" {
		return "", refused("the manifest comes first")
	}
	raw, err := io.ReadAll(io.LimitReader(part, maxManifest+1))
	if err != nil {
		return "", cutOff(err)
	}
	if len(raw) > maxManifest {
		return "", refused("the manifest is too large")
	}
	m, err := parseManifest(raw)
	if err != nil {
		return "", err
	}

	k, err := u.begin()
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			u.forget(k)
		}
	}()
	root, err := os.OpenRoot(k.dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := m.create(root); err != nil {
		return "", err
	}
	for _, f := range m.Files {
		part, err := mr.NextPart()
		if err == io.EOF {
			return "", refused("fewer files than the manifest lists")
		}
		if err != nil {
			return "", cutOff(err)
		}
		if part.FormName() != "f" {
			return "", refused("a file part is not named f")
		}
		if err := m.write(root, f, part); err != nil {
			return "", err
		}
	}
	if _, err := mr.NextPart(); err != io.EOF {
		if err == nil {
			return "", refused("more files than the manifest lists")
		}
		return "", cutOff(err)
	}
	granted = filepath.Join(k.dir, m.Root)
	u.finish(k, granted)
	return granted, nil
}

// create makes the folder of the upload and its listed directories, which stay
// empty: they are what the import's notes name.
func (m *manifest) create(root *os.Root) error {
	if m.Kind == "folder" {
		if err := root.Mkdir(m.Root, 0o700); err != nil {
			return err
		}
	}
	for _, d := range m.Dirs {
		if err := m.mkdirAll(root, path.Join(m.Root, d)); err != nil {
			return err
		}
	}
	return nil
}

// mkdirAll makes a directory of the upload. What is already there under a
// name that only differs in case, on a file system that does not tell them
// apart, is a duplicate.
func (m *manifest) mkdirAll(root *os.Root, dir string) error {
	if err := root.MkdirAll(dir, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENOTDIR) {
			return refused("duplicate path in upload: %s", shown(dir))
		}
		return err
	}
	return nil
}

// write stores one file part, which must have exactly the size declared.
func (m *manifest) write(root *os.Root, f manifestFile, src io.Reader) (err error) {
	rel := m.Root
	if m.Kind == "folder" {
		rel = path.Join(m.Root, f.Path)
		if dir := path.Dir(rel); dir != m.Root {
			if err := m.mkdirAll(root, dir); err != nil {
				return err
			}
		}
	}
	out, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return refused("duplicate path in upload: %s", shown(f.Path))
		}
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	// One byte more than declared tells that there is more.
	n, err := io.Copy(out, io.LimitReader(src, f.Size+1))
	if err != nil {
		return cutOff(err)
	}
	if n != f.Size {
		return refused("%s is not the size the manifest declares", shown(f.Path))
	}
	return nil
}
