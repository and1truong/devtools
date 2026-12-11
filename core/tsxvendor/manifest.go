package tsxvendor

// The manifest of the bundle and the check made of it at startup (spec 09 line
// 55).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// What wrapper.html leaves to be filled in for one artifact. Replace them, and
// VendorPrefix, in one pass: a title may spell any of them.
const (
	PlaceholderTitle    = "__ART_TITLE__"
	PlaceholderEntry    = "__ART_ENTRY__"
	PlaceholderTailwind = "__ART_TAILWIND__"
	// VendorPrefix starts every reference of the wrapper to a file of the
	// bundle.
	VendorPrefix = "./vendor/"
)

const (
	manifestName = "manifest.json"
	wrapperName  = "wrapper.html"
	reactFile    = "react.js"
	runtimeFile  = "runtime.js"
	tailwindFile = "tailwind.js"
)

// File is one file of the bundle.
type File struct {
	Name   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is manifest.json.
type Manifest struct {
	// Hash names this content of the bundle: Hash(Files).
	Hash string `json:"hash"`
	// Modules are the packages a TSX artifact may import.
	Modules  []string          `json:"modules"`
	Versions map[string]string `json:"versions"`
	// Files are sorted by name.
	Files []File `json:"files"`
}

// Bundle is a bundle that passed the check.
type Bundle struct {
	Manifest
	// FS holds the files of the manifest.
	FS fs.FS
	// Wrapper is the page of a TSX artifact, with its placeholders.
	Wrapper string
}

// Hash is the first 12 hex digits of the SHA-256 over the names and hashes of
// the files, which must be sorted by name. ccviewer/tsxvendor/build.ts does the
// same.
func Hash(files []File) string {
	sum := sha256.New()
	for _, f := range files {
		fmt.Fprintf(sum, "%s\n%s\n", f.Name, f.SHA256)
	}
	return hex.EncodeToString(sum.Sum(nil))[:12]
}

// isReactModule reports a package that shares the one React file.
func isReactModule(name string) bool {
	root, _, _ := strings.Cut(name, "/")
	return root == "react" || root == "react-dom"
}

// moduleFile is the file a package is loaded from, as vendorFile in
// tools/tsx-artifact/analyze.ts names it.
func moduleFile(name string) string {
	if isReactModule(name) {
		return reactFile
	}
	return strings.ReplaceAll(name, "/", "-") + ".js"
}

// Load reads the manifest of fsys and checks that every file it lists is there
// with the listed content, that nothing the app needs is missing and that the
// wrapper page can be filled in and loads only the bundle.
func Load(fsys fs.FS) (*Bundle, error) {
	data, err := fs.ReadFile(fsys, manifestName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("not built into this program (run make vendor, then build again)")
	}
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	if len(m.Modules) == 0 {
		return nil, fmt.Errorf("%s lists no modules", manifestName)
	}
	b := &Bundle{Manifest: m, FS: fsys}
	listed := map[string]bool{}
	previous := ""
	for _, f := range m.Files {
		// Flat, and each name once.
		if !fs.ValidPath(f.Name) || f.Name == "." || strings.Contains(f.Name, "/") || f.Name <= previous {
			return nil, fmt.Errorf("%s: bad or unsorted file name %q", manifestName, f.Name)
		}
		previous = f.Name
		content, err := fs.ReadFile(fsys, f.Name)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		if int64(len(content)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
			return nil, fmt.Errorf("%s does not match the manifest", f.Name)
		}
		listed[f.Name] = true
		if f.Name == wrapperName {
			b.Wrapper = string(content)
		}
	}
	if m.Hash != Hash(m.Files) {
		return nil, fmt.Errorf("%s: the hash does not match the files", manifestName)
	}
	required := []string{reactFile, runtimeFile, tailwindFile, wrapperName}
	for _, module := range m.Modules {
		required = append(required, moduleFile(module))
	}
	for _, name := range required {
		if !listed[name] {
			return nil, fmt.Errorf("%s does not list %s", manifestName, name)
		}
	}
	if err := checkWrapper(b.Wrapper, m.Modules, listed); err != nil {
		return nil, fmt.Errorf("%s: %w", wrapperName, err)
	}
	return b, nil
}

var (
	importMapPattern = regexp.MustCompile(`(?s)<script type="importmap">(.*?)</script>`)
	vendorReference  = regexp.MustCompile(regexp.QuoteMeta(VendorPrefix) + `([^"'<>\s]*)`)
)

func checkWrapper(page string, modules []string, listed map[string]bool) error {
	runtime := `<script type="module" src="` + VendorPrefix + runtimeFile + `"></script>`
	// Each placeholder in its place, and nowhere else.
	for _, want := range []struct{ part, once string }{
		{"<title>" + PlaceholderTitle + "</title>", PlaceholderTitle},
		{`<meta name="artifact-entry" content="` + PlaceholderEntry + `">`, PlaceholderEntry},
		{`<meta name="artifact-tailwind" content="` + PlaceholderTailwind + `">`, PlaceholderTailwind},
		{`<div id="root"></div>`, `id="root"`},
		{runtime, runtimeFile},
	} {
		if strings.Count(page, want.part) != 1 || strings.Count(page, want.once) != 1 {
			return fmt.Errorf("needs exactly one %s", want.part)
		}
	}
	// The import map and the runtime are all the script there is, and none of
	// it comes from elsewhere.
	maps := importMapPattern.FindAllStringSubmatchIndex(page, -1)
	if len(maps) != 1 || strings.Count(page, "<script") != 2 {
		return errors.New("needs one import map and the runtime script, and no other script")
	}
	// A browser ignores an import map that comes after a module.
	if maps[0][0] > strings.Index(page, runtime) {
		return errors.New("the import map comes after the runtime script")
	}
	if strings.Contains(page, "http:") || strings.Contains(page, "https:") {
		return errors.New("refers to another server")
	}
	var importMap struct {
		Imports map[string]string `json:"imports"`
	}
	if err := json.Unmarshal([]byte(page[maps[0][2]:maps[0][3]]), &importMap); err != nil {
		return fmt.Errorf("import map: %w", err)
	}
	var react []string
	for _, module := range modules {
		if !isReactModule(module) {
			continue
		}
		react = append(react, module)
		if importMap.Imports[module] != VendorPrefix+reactFile {
			return fmt.Errorf("the import map does not point %s at %s", module, reactFile)
		}
	}
	for name := range importMap.Imports {
		if !slices.Contains(react, name) {
			return fmt.Errorf("the import map has %s, which is not a React module", name)
		}
	}
	for _, m := range vendorReference.FindAllStringSubmatch(page, -1) {
		if !listed[m[1]] {
			return fmt.Errorf("refers to %q, which is not in the bundle", m[1])
		}
	}
	return nil
}
