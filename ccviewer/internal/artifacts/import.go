package artifacts

// Making an artifact of a file, a folder or a zip on this machine (spec 09 lines
// 23 to 39; decision B: paths instead of an upload). Everything in them is
// hostile input. Files are copied into a new directory under staging/, which is
// renamed to items/<id>/ when complete.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"ccviewer/internal/redact"
)

// limits bound one upload.
type limits struct {
	// bytes bounds what is read and, apart from that, what is stored.
	bytes int64
	files int
}

var defaultLimits = limits{bytes: 200 << 20, files: 2000}

const (
	// maxWalkDepth is where the walk of a folder gives up. Files deeper than
	// maxPathSegments are refused by name before that.
	maxWalkDepth = 4 * maxPathSegments
	// maxSourcesBytes bounds the TSX sources an inspection returns.
	maxSourcesBytes = 5 << 20
	// maxTreeFiles is how many paths an inspection returns.
	maxTreeFiles = 60
	// tsxHeadLines is how many lines of a component an inspection returns.
	tsxHeadLines = 18
)

// uploadFile is one file of what was chosen.
type uploadFile struct {
	// path is relative, with "/".
	path string
	// size is what the file system or the zip says, not yet counted.
	size int64
	open func() (io.ReadCloser, error)
}

// upload is a file, a folder or a zip whose paths passed every check, before
// its content is read.
type upload struct {
	source string
	// name is the original name, cleaned.
	name string
	// files are sorted by path.
	files []uploadFile
	// notes tell what was left out.
	notes []string
	// unreadable is what to say when content cannot be read.
	unreadable error
	close      func() error
}

func (u *upload) size() (n int64) {
	for _, f := range u.files {
		n += f.size
	}
	return n
}

// sourceError marks a failure to read what was chosen, apart from one to write.
type sourceError struct{ err error }

func (e sourceError) Error() string { return e.err.Error() }

// openRegular opens a file without waiting, as opening a named pipe would, and
// refuses what is not a regular file.
func openRegular(open func(flag int) (*os.File, error)) (*os.File, fs.FileInfo, error) {
	f, err := open(os.O_RDONLY | syscall.O_NONBLOCK)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not a regular file")
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// openUpload looks at the one path the user chose. A symlink there is followed,
// since the user picked it; none inside a folder or a zip is.
func (s *Service) openUpload(ctx context.Context, paths []string) (*upload, error) {
	switch {
	case len(paths) == 0:
		return nil, ErrNothingChosen
	case len(paths) > 1:
		return nil, ErrSeveralItems
	case !filepath.IsAbs(paths[0]):
		return nil, ErrBadPath
	}
	chosen := filepath.Clean(paths[0])
	name := cleanOriginName(filepath.Base(chosen))
	unreadable := redact.Safe(name + " could not be read")
	info, err := os.Stat(chosen)
	if err != nil {
		log.Printf("import: %v", err)
		return nil, unreadable
	}
	if info.IsDir() {
		return s.openFolder(ctx, chosen, name)
	}
	isZip := strings.EqualFold(filepath.Ext(chosen), ".zip")
	// What a zip holds is looked at file by file.
	if !isZip && skippedPart(filepath.Base(chosen), false) != "" {
		return nil, redact.Safe(name + " looks like a hidden or sensitive file and was not imported")
	}
	// By the name on disk: name may have lost its end to the length limit.
	entry, supported := fileEntry(filepath.Base(chosen))
	if !isZip && !supported {
		return nil, redact.Safe(name + " is not supported")
	}
	f, info, err := openRegular(func(flag int) (*os.File, error) { return os.OpenFile(chosen, flag, 0) })
	if err != nil {
		log.Printf("import: %v", err)
		return nil, unreadable
	}
	if isZip {
		return s.openZip(f, info.Size(), name)
	}
	if info.Size() > s.limit.bytes {
		f.Close()
		return nil, ErrTooLarge
	}
	file := uploadFile{path: entry, size: info.Size(), open: func() (io.ReadCloser, error) {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return io.NopCloser(f), nil
	}}
	return &upload{source: SourceFile, name: name, files: []uploadFile{file}, unreadable: unreadable, close: f.Close}, nil
}

// openFolder lists the files of a folder. Their paths are relative to it, so
// its own name is not part of them.
func (s *Service) openFolder(ctx context.Context, dir, name string) (_ *upload, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		log.Printf("import: %v", err)
		return nil, ErrFolderUnreadable
	}
	defer func() {
		if err != nil {
			root.Close()
		}
	}()
	var left skips
	files, err := s.walk(ctx, root, &left)
	var source sourceError
	if errors.As(err, &source) {
		log.Printf("import: %v", source.err)
		return nil, ErrFolderUnreadable
	}
	if err != nil {
		return nil, err
	}
	// Junk counts here, though it is not stored.
	var total int64
	for _, f := range files {
		if total += f.size; total > s.limit.bytes {
			return nil, ErrTooLarge
		}
	}
	slices.SortFunc(files, func(a, b uploadFile) int { return strings.Compare(a.path, b.path) })
	for _, f := range files {
		if err := checkPath(f.path); err != nil {
			return nil, err
		}
	}
	if files, err = settle(files); err != nil {
		return nil, err
	}
	return &upload{source: SourceFolder, name: name, files: files, notes: left.notes(),
		unreadable: ErrFolderUnreadable, close: root.Close}, nil
}

// walk returns the files under root that can be imported and records the rest in
// left. Symlinks and special files are left out, never followed: following one
// could copy a file from anywhere on the machine into an artifact, whose script
// can send it away. Hidden and sensitive paths are left out unopened. It stops as
// soon as there are too many files.
func (s *Service) walk(ctx context.Context, root *os.Root, left *skips) ([]uploadFile, error) {
	var files []uploadFile
	// Directories count apart, generously, so that a huge tree of empty ones
	// ends too.
	dirs := 0
	var visit func(dir string, depth int) error
	visit = func(dir string, depth int) error {
		d, err := root.Open(dir)
		if err != nil {
			return sourceError{err}
		}
		defer d.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, readErr := d.ReadDir(256)
			for _, e := range entries {
				name := path.Join(dir, e.Name())
				info, err := root.Lstat(name)
				if err != nil {
					return sourceError{err}
				}
				// Junk is dropped without a word, by settle.
				junk := junkPath(name)
				if !junk {
					if part := skippedPart(name, info.IsDir()); part != "" {
						left.addHidden(part)
						continue
					}
				}
				switch {
				case info.IsDir():
					if depth == maxWalkDepth {
						return unsafePath(name)
					}
					if dirs++; dirs > 5*s.limit.files {
						return ErrTooManyFiles
					}
					if err := visit(name, depth+1); err != nil {
						return err
					}
				case !info.Mode().IsRegular():
					if !junk {
						left.links++
					}
				default:
					if len(files) == s.limit.files {
						return ErrTooManyFiles
					}
					files = append(files, uploadFile{path: name, size: info.Size(), open: func() (io.ReadCloser, error) {
						// os.Root keeps a name that became a symlink since the
						// walk inside the folder.
						f, _, err := openRegular(func(flag int) (*os.File, error) { return root.OpenFile(name, flag, 0) })
						if err != nil {
							return nil, err
						}
						return f, nil
					}})
				}
			}
			if readErr == io.EOF {
				return nil
			}
			if readErr != nil {
				return sourceError{readErr}
			}
		}
	}
	return files, visit(".", 0)
}

// contextReader stops a copy whose caller gave up.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	if err != nil && err != io.EOF {
		err = sourceError{err}
	}
	return n, err
}

// copyFile writes the content of f to w and takes its bytes, as they are
// counted, from left.
func (s *Service) copyFile(ctx context.Context, w io.Writer, f uploadFile, left *int64) (int64, error) {
	r, err := f.open()
	if err != nil {
		return 0, sourceError{err}
	}
	defer r.Close()
	// One byte more than there is room for tells that there is too much.
	n, err := io.Copy(w, io.LimitReader(contextReader{ctx, r}, *left+1))
	if err != nil {
		return n, err
	}
	if n > *left {
		return n, ErrTooLarge
	}
	*left -= n
	return n, nil
}

// readFailure turns a sourceError into what the user is told about u.
func readFailure(u *upload, err error) error {
	var source sourceError
	if errors.As(err, &source) {
		log.Printf("import: %v", source.err)
		return u.unreadable
	}
	return err
}

// nonSpace notes whether anything written to it is not whitespace.
type nonSpace struct{ seen bool }

func (n *nonSpace) Write(p []byte) (int, error) {
	n.seen = n.seen || len(bytes.TrimLeft(p, " \t\r\n\v\f")) > 0
	return len(p), nil
}

// headBuffer keeps the first maxEntryRead bytes written to it.
type headBuffer struct{ data []byte }

func (h *headBuffer) Write(p []byte) (int, error) {
	h.data = append(h.data, p[:min(len(p), maxEntryRead-len(h.data))]...)
	return len(p), nil
}

// stage copies the files of u into dir, which is empty: new files only, 0600 in
// directories 0700. It returns the bytes written and the start of the entry.
func (s *Service) stage(ctx context.Context, dir string, u *upload, entry string) (size int64, start []byte, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, nil, err
	}
	defer root.Close()
	left := s.limit.bytes
	head := &headBuffer{}
	content := &nonSpace{}
	for _, f := range u.files {
		// Two names the paths tell apart can be one to the file system, as
		// "é" written two ways is on macOS: the name is then taken.
		taken := func(err error) error {
			if errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.EISDIR) {
				return duplicatePath(f.path)
			}
			return err
		}
		if parent := path.Dir(f.path); parent != "." {
			if err := root.MkdirAll(parent, 0o700); err != nil {
				return 0, nil, taken(err)
			}
		}
		out, err := root.OpenFile(f.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return 0, nil, taken(err)
		}
		var w io.Writer = out
		if f.path == entry {
			w = io.MultiWriter(out, head, content)
		}
		n, err := s.copyFile(ctx, w, f, &left)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return 0, nil, readFailure(u, err)
		}
		size += n
	}
	if u.source == SourceFile && !content.seen {
		return 0, nil, redact.Safe(u.name + " is empty")
	}
	return size, head.data, nil
}

// isScript reports a file the TSX import analysis reads.
func isScript(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".tsx", ".ts", ".jsx", ".js":
		return true
	}
	return false
}

// readAll returns the content of f, which takes its bytes from left.
func (s *Service) readAll(ctx context.Context, u *upload, f uploadFile, left *int64) ([]byte, error) {
	var b bytes.Buffer
	if _, err := s.copyFile(ctx, &b, f, left); err != nil {
		return nil, readFailure(u, err)
	}
	return b.Bytes(), nil
}

// sources returns the scripts of a TSX upload, or ok false when they are too
// large together: a part of them would make the analysis report files as
// missing that are there.
func (s *Service) sources(ctx context.Context, u *upload) (list []ArtifactSourceFile, ok bool, err error) {
	left := int64(maxSourcesBytes)
	for _, f := range u.files {
		if !isScript(f.path) {
			continue
		}
		data, err := s.readAll(ctx, u, f, &left)
		if errors.Is(err, ErrTooLarge) {
			return []ArtifactSourceFile{}, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		// Bindings cannot carry what is not UTF-8.
		list = append(list, ArtifactSourceFile{Path: f.path, Text: strings.ToValidUTF8(string(data), "�")})
	}
	return list, true, nil
}

// checkNotBlank refuses a single file with nothing but whitespace, reading no
// further than the first other byte.
func checkNotBlank(ctx context.Context, u *upload) error {
	r, err := u.files[0].open()
	if err != nil {
		return readFailure(u, sourceError{err})
	}
	defer r.Close()
	content := &nonSpace{}
	chunk := make([]byte, 32<<10)
	src := contextReader{ctx, r}
	for !content.seen {
		n, err := src.Read(chunk)
		content.Write(chunk[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return readFailure(u, err)
		}
	}
	if !content.seen {
		return redact.Safe(u.name + " is empty")
	}
	return nil
}

// entryStart returns the first maxEntryRead bytes of the entry of u.
func entryStart(ctx context.Context, u *upload, entry string) ([]byte, error) {
	i := slices.IndexFunc(u.files, func(f uploadFile) bool { return f.path == entry })
	r, err := u.files[i].open()
	if err != nil {
		return nil, readFailure(u, sourceError{err})
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, r}, maxEntryRead))
	if err != nil {
		return nil, readFailure(u, err)
	}
	return data, nil
}

// previewText makes text of the start of a file for a page to show: no byte
// order mark, no character cut in half at the read limit, and nothing a binding
// cannot carry.
func previewText(start []byte) string {
	if len(start) == maxEntryRead {
		// Back to where the last character begins, and drop it if the limit cut it.
		i := len(start) - 1
		for i > 0 && len(start)-i < utf8.UTFMax && !utf8.RuneStart(start[i]) {
			i--
		}
		if !utf8.FullRune(start[i:]) {
			start = start[:i]
		}
	}
	return strings.ToValidUTF8(string(bytes.TrimPrefix(start, []byte("\ufeff"))), "�")
}

// firstLines returns the first n lines of text, without their line ends at the
// end.
func firstLines(text string, n int) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		if n == 0 {
			break
		}
		n--
		b.WriteString(strings.TrimRight(line, "\r\n"))
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Inspect checks the file, folder or zip at the one path and says what artifact
// it would make, writing nothing. Content is only read where the answer needs
// it, so Create can still refuse a damaged zip.
func (s *Service) Inspect(ctx context.Context, paths []string) (ArtifactInspection, error) {
	var none ArtifactInspection
	u, err := s.openUpload(ctx, paths)
	if err != nil {
		return none, err
	}
	defer u.close()
	entry, notes, err := selectEntry(u.source, u.files)
	if err != nil {
		return none, err
	}
	if u.source == SourceFile {
		if err := checkNotBlank(ctx, u); err != nil {
			return none, err
		}
	}
	result := ArtifactInspection{
		Source:    u.source,
		Name:      u.name,
		Kind:      kindOfEntry(entry),
		Entry:     entry,
		Files:     []string{},
		FileCount: len(u.files),
		Size:      u.size(),
		Notes:     append(notes, u.notes...),
		Sources:   []ArtifactSourceFile{},
	}
	for _, f := range u.files[:min(len(u.files), maxTreeFiles)] {
		result.Files = append(result.Files, f.path)
	}
	// The tree highlights the entry, so it is always there; sorted still, as
	// it comes after all those shown.
	if !slices.Contains(result.Files, entry) {
		result.Files[len(result.Files)-1] = entry
	}
	start, err := entryStart(ctx, u, entry)
	if err != nil {
		return none, err
	}
	result.Title = formTitle(result.Kind, u.source, len(u.files), start, u.name)
	switch result.Kind {
	case KindHTML:
		result.PreviewHTML = previewText(start)
	case KindMarkdown:
		preview := markdownPreview(start)
		result.MDPreview = &preview
	case KindTSX:
		result.TSXHead = firstLines(previewText(start), tsxHeadLines)
	}
	if result.Kind == KindTSX {
		sources, ok, err := s.sources(ctx, u)
		if err != nil {
			return none, err
		}
		result.Sources = append(result.Sources, sources...)
		result.SourcesOmitted = !ok
	}
	return result, nil
}

// Create makes an artifact of the file, folder or zip at the one path of the
// request. It appears whole or not at all.
func (s *Service) Create(ctx context.Context, req ArtifactCreate) (ArtifactCreated, error) {
	var none ArtifactCreated
	title := strings.TrimSpace(req.Title)
	var err error
	if title != "" {
		if title, err = cleanTitle(title); err != nil {
			return none, err
		}
	}
	description, err := cleanDescription(req.Description)
	if err != nil {
		return none, err
	}
	tags, err := cleanTags(req.Tags)
	if err != nil {
		return none, err
	}
	u, err := s.openUpload(ctx, req.Paths)
	if err != nil {
		return none, err
	}
	defer u.close()
	entry, notes, err := selectEntry(u.source, u.files)
	if err != nil {
		return none, err
	}

	staged, err := os.MkdirTemp(s.staging, "import-")
	if err != nil {
		return none, fmt.Errorf("import: %w", err)
	}
	// Gone once renamed.
	defer func() {
		if err := os.RemoveAll(staged); err != nil {
			log.Printf("import: removing the staged files: %v", err)
		}
	}()
	size, start, err := s.stage(ctx, staged, u, entry)
	if err != nil {
		return none, err
	}

	a := Artifact{
		Title:       title,
		Description: description,
		Tags:        tags,
		Kind:        kindOfEntry(entry),
		Entry:       entry,
		Source:      u.source,
		OriginName:  u.name,
		Size:        size,
		Files:       len(u.files),
	}
	if a.Title == "" {
		a.Title = deriveTitle(a.Kind, start, u.name)
	}
	if a.Kind == KindMarkdown {
		preview := markdownPreview(start)
		a.MDPreview = &preview
	}
	if err := s.publish(ctx, staged, req.Slug, &a); err != nil {
		return none, err
	}
	return ArtifactCreated{Artifact: a, Notes: append(notes, u.notes...)}, nil
}

// publish gives the staged files an id, moves them to items/ and records the
// artifact, leaving no folder behind when that fails.
func (s *Service) publish(ctx context.Context, staged, slug string, a *Artifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	// Once the files are in items/, a caller that gives up changes nothing.
	ctx = context.WithoutCancel(ctx)
	id, err := s.nextID(ctx, slugBase(slug, a.Title, a.OriginName))
	if err != nil {
		return err
	}
	a.ID = id
	a.CreatedAt = s.now().UnixMilli()
	a.UpdatedAt = a.CreatedAt
	if err := os.Rename(staged, filepath.Join(s.items, id)); err != nil {
		return fmt.Errorf("import: %w", err)
	}
	err = func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := insert(ctx, tx, *a); err != nil {
			return err
		}
		return tx.Commit()
	}()
	if err != nil {
		if removeErr := s.removeFiles(id); removeErr != nil {
			log.Printf("import: removing artifact %s that was not recorded: %v", id, removeErr)
		}
		return fmt.Errorf("import: %w", err)
	}
	return nil
}
