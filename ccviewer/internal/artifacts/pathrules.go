package artifacts

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"ccviewer/internal/redact"
)

// The rules for the paths of an upload (spec 09 lines 25, 31 and 35, and
// docs/plan/03-gap-decisions.md G11). Paths are relative and use "/". A path is
// never rewritten: a bad one refuses the whole upload.

const (
	maxPathBytes      = 240
	maxPathSegments   = 16
	maxSegmentBytes   = 255
	maxShownPathRunes = 120
	// maxShownSkips is how many of the paths left out a note names.
	maxShownSkips = 5
)

// shownPath is a path as an error shows it: without control characters, at most
// 120 characters.
func shownPath(p string) string {
	p = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(p, "�"))
	return cutRunes(p, maxShownPathRunes)
}

// The errors about one path are composed here from a name the user chose.

func unsafePath(p string) error {
	return redact.Safe("unsafe path in upload: " + shownPath(p))
}

func duplicatePath(p string) error {
	return redact.Safe("duplicate path in upload: " + shownPath(p))
}

func symlinkPath(p string) error {
	return redact.Safe("symlinks are not allowed: " + shownPath(p))
}

// driveName reports a path that starts as one of a Windows drive, which is
// refused on every system.
func driveName(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ('a' <= p[0]|0x20 && p[0]|0x20 <= 'z')
}

// checkPath refuses a path that must not become a file of an artifact.
func checkPath(p string) error {
	// fs.ValidPath refuses a leading slash, ".", ".." and empty segments, and
	// what is not UTF-8, but accepts "." alone.
	if p == "" || p == "." || len(p) > maxPathBytes || strings.ContainsAny(p, "\\\x00") ||
		driveName(p) || !fs.ValidPath(p) || !filepath.IsLocal(filepath.FromSlash(p)) {
		return unsafePath(p)
	}
	segments := strings.Split(p, "/")
	if len(segments) > maxPathSegments {
		return unsafePath(p)
	}
	for _, segment := range segments {
		if len(segment) > maxSegmentBytes {
			return unsafePath(p)
		}
	}
	return nil
}

// junkPath reports what macOS adds by itself, which is dropped without a word.
func junkPath(p string) bool {
	for segment := range strings.SplitSeq(p, "/") {
		if segment == "__MACOSX" || segment == ".DS_Store" {
			return true
		}
	}
	return false
}

// sensitiveNames are the files that hold keys, credentials or other secrets
// (G11 item 1), as path.Match patterns of a lowercase name.
var sensitiveNames = []string{
	// Keys and key stores.
	"*.pem", "*.key", "*.p8", "*.p12", "*.pfx", "*.ppk", "*.jks", "*.keystore", "*.kdbx",
	"id_rsa*", "id_dsa*", "id_ecdsa*", "id_ed25519*",
	// Credentials and settings that carry secrets.
	"*.env", "credentials*.json", "client_secret*.json", "service-account*.json", "serviceaccountkey.json",
	"secrets.yaml", "secrets.yml",
	// State and data.
	"*.tfstate", "*.tfstate.backup", "*.tfvars", "*.sqlite", "*.sqlite3", "*.sqlite-wal", "*.sqlite-journal",
}

// sensitive reports the lowercase name of a file that sensitiveNames covers.
func sensitive(name string) bool {
	return slices.ContainsFunc(sensitiveNames, func(pattern string) bool {
		// It fails on a malformed pattern only, and none of these is.
		matched, _ := path.Match(pattern, name)
		return matched
	})
}

// skippedPart returns what keeps p out of an artifact, "" when nothing does: the
// path up to the first hidden name or node_modules directory, which ends in "/"
// when it is a directory, or p when it is a sensitive file. An artifact's
// script can read its own files and send them away (R10), so a project's .env or
// .git must not become one of them. Case does not count, as it does not to the
// file system of a Mac.
func skippedPart(p string, isDir bool) string {
	segments := strings.Split(p, "/")
	for i, segment := range segments {
		dir := isDir || i < len(segments)-1
		name := strings.ToLower(segment)
		skip := strings.HasPrefix(name, ".") && name != ".well-known" ||
			dir && name == "node_modules" ||
			!dir && sensitive(name)
		if !skip {
			continue
		}
		part := strings.Join(segments[:i+1], "/")
		if dir {
			part += "/"
		}
		return part
	}
	return ""
}

// skips is what a folder or a zip holds that is not imported.
type skips struct {
	// hidden counts the hidden and sensitive files, a directory left out whole
	// as one; first are the first of their paths in order.
	hidden int
	first  []string
	// links counts the symlinks and special files.
	links int
}

func (s *skips) addHidden(part string) {
	s.hidden++
	i, _ := slices.BinarySearch(s.first, part)
	s.first = slices.Insert(s.first, i, part)
	s.first = s.first[:min(len(s.first), maxShownSkips)]
}

// notes tells the user what was left out.
func (s *skips) notes() []string {
	var notes []string
	if s.hidden > 0 {
		var shown []string
		for _, p := range s.first {
			shown = append(shown, shownPath(p))
		}
		if s.hidden > len(shown) {
			shown = append(shown, "…")
		}
		notes = append(notes, fmt.Sprintf("Skipped %d hidden or sensitive files: %s", s.hidden, strings.Join(shown, ", ")))
	}
	if s.links > 0 {
		notes = append(notes, fmt.Sprintf("Skipped %d links or special files", s.links))
	}
	return notes
}

// pathKey is equal for two paths that can be one file: they differ only in case
// or in how their accents are written (NFC or NFD).
func pathKey(p string) string {
	return norm.NFC.String(strings.ToLower(norm.NFC.String(p)))
}

// settle turns the files of a folder or a zip, whose paths passed checkPath,
// into those of the artifact: junk dropped, no two paths that can be one file,
// sorted by path.
func settle(files []uploadFile) ([]uploadFile, error) {
	files = slices.DeleteFunc(files, func(f uploadFile) bool { return junkPath(f.path) })
	slices.SortStableFunc(files, func(a, b uploadFile) int { return strings.Compare(a.path, b.path) })
	// Neither a file nor a directory may have the name of another file.
	isFile, isDir := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		key := pathKey(f.path)
		if isFile[key] || isDir[key] {
			return nil, duplicatePath(f.path)
		}
		isFile[key] = true
		for i := range len(key) {
			if key[i] != '/' {
				continue
			}
			if isFile[key[:i]] {
				return nil, duplicatePath(f.path)
			}
			isDir[key[:i]] = true
		}
	}
	return files, nil
}

// unwrap removes the top-level directory that holds every file of a zip, as a
// zip of a folder has one. A folder the user chose keeps its own.
func unwrap(files []uploadFile) {
	// Removing one prefix from every path keeps their order.
	if prefix := sharedDir(files); prefix != "" {
		for i := range files {
			files[i].path = files[i].path[len(prefix):]
		}
	}
}

// sharedDir returns the top-level directory, with its "/", that holds every
// file, or "".
func sharedDir(files []uploadFile) string {
	shared := ""
	for _, f := range files {
		i := strings.IndexByte(f.path, '/')
		if i < 0 || shared != "" && f.path[:i+1] != shared {
			return ""
		}
		shared = f.path[:i+1]
	}
	return shared
}
