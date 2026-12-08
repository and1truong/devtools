package artifacts

import (
	"slices"
	"strings"

	"ccviewer/internal/redact"
)

// Which file an artifact starts with (spec 09 lines 27 and 37).

// The names of an entry file, the one that wins first.
var entryNames = []string{"index.html", entryMarkdown, "index.tsx", "index.jsx"}

// kindOfEntry is the kind of an artifact with the entry.
func kindOfEntry(entry string) string {
	switch entry {
	case "index.html":
		return KindHTML
	case entryMarkdown:
		return KindMarkdown
	}
	return KindTSX
}

// fileEntry is the entry name a single file of the name is stored under.
func fileEntry(name string) (entry string, ok bool) {
	lower := strings.ToLower(name)
	for suffix, entry := range map[string]string{
		".html": "index.html", ".htm": "index.html", ".md": entryMarkdown,
		".tsx": "index.tsx", ".jsx": "index.jsx",
	} {
		if strings.HasSuffix(lower, suffix) {
			return entry, true
		}
	}
	return "", false
}

// selectEntry finds the entry among the files at the root, whatever their case,
// and gives it its lowercase name, the one the artifact records: so the file is
// there under that name on every file system. notes tell of the other entries
// found and is never nil.
func selectEntry(source string, files []uploadFile) (entry string, notes []string, err error) {
	if len(files) == 0 {
		return "", nil, redact.Safe("This " + source + " is empty")
	}
	at := map[string]int{}
	for i, f := range files {
		if lower := strings.ToLower(f.path); slices.Contains(entryNames, lower) {
			at[lower] = i
		}
	}
	var found []string
	for _, name := range entryNames {
		if _, ok := at[name]; ok {
			found = append(found, name)
		}
	}
	notes = []string{}
	switch len(found) {
	case 0:
		return "", nil, redact.Safe("No index.html, index.md, index.tsx or index.jsx found in this " + source)
	case 1:
	case 2:
		notes = append(notes, "Both "+found[0]+" and "+found[1]+" found, using "+found[0]+".")
	default:
		last := len(found) - 1
		notes = append(notes, "Found "+strings.Join(found[:last], ", ")+" and "+found[last]+", using "+found[0]+".")
	}
	entry = found[0]
	if i := at[entry]; files[i].path != entry {
		files[i].path = entry
		slices.SortFunc(files, func(a, b uploadFile) int { return strings.Compare(a.path, b.path) })
	}
	return entry, notes, nil
}
