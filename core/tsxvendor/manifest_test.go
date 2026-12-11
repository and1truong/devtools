package tsxvendor_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"devtools/core/tsxvendor"
	"devtools/core/tsxvendor/tsxvendortest"
)

func load(t *testing.T, fsys fs.FS) *tsxvendor.Bundle {
	t.Helper()
	b, err := tsxvendor.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wantError(t *testing.T, fsys fs.FS, want string) {
	t.Helper()
	b, err := tsxvendor.Load(fsys)
	if err == nil {
		t.Fatalf("accepted, want %q", want)
	}
	if b != nil || !strings.Contains(err.Error(), want) {
		t.Errorf("bundle %v, error %q, want %q", b, err, want)
	}
}

func TestLoad(t *testing.T) {
	b := load(t, tsxvendortest.Bundle())
	if len(b.Hash) != 12 || strings.Trim(b.Hash, "0123456789abcdef") != "" {
		t.Errorf("hash = %q", b.Hash)
	}
	if !slices.Equal(b.Modules, tsxvendortest.Modules) || b.Wrapper != tsxvendortest.Wrapper {
		t.Errorf("bundle = %+v", b)
	}
	// The hash follows the content.
	contents := tsxvendortest.Contents()
	contents["runtime.js"] = "export const changed = 1;"
	if other := load(t, tsxvendortest.FS(contents, tsxvendortest.Manifest(contents))); other.Hash == b.Hash {
		t.Error("two contents have one hash")
	}
}

// The value build.ts computes the same way.
func TestHash(t *testing.T) {
	files := []tsxvendor.File{{Name: "a.js", SHA256: "01"}, {Name: "b.js", SHA256: "02"}}
	// printf 'a.js\n01\nb.js\n02\n' | shasum -a 256
	if got, want := tsxvendor.Hash(files), "33988a8e5a52"; got != want {
		t.Errorf("hash = %q, want %q", got, want)
	}
}

func TestLoadBroken(t *testing.T) {
	cases := []struct {
		name   string
		damage func(contents map[string]string, m *tsxvendor.Manifest, fsys fstest.MapFS)
		want   string
	}{
		{"not built", func(_ map[string]string, _ *tsxvendor.Manifest, f fstest.MapFS) { delete(f, "manifest.json") }, "make vendor"},
		{"manifest is not JSON", func(_ map[string]string, _ *tsxvendor.Manifest, f fstest.MapFS) {
			f["manifest.json"] = &fstest.MapFile{Data: []byte("{")}
		}, "manifest.json"},
		{"a file is gone", func(_ map[string]string, _ *tsxvendor.Manifest, f fstest.MapFS) { delete(f, "recharts.js") }, "recharts.js"},
		{"a file has other content of the same size", func(c map[string]string, _ *tsxvendor.Manifest, f fstest.MapFS) {
			f["react.js"] = &fstest.MapFile{Data: []byte(strings.ToUpper(c["react.js"]))}
		}, "react.js does not match"},
		{"a file was cut short", func(_ map[string]string, _ *tsxvendor.Manifest, f fstest.MapFS) {
			f["tailwind.js"] = &fstest.MapFile{}
		}, "tailwind.js does not match"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			contents := tsxvendortest.Contents()
			m := tsxvendortest.Manifest(contents)
			fsys := tsxvendortest.FS(contents, m)
			c.damage(contents, &m, fsys)
			wantError(t, fsys, c.want)
		})
	}
}

func TestLoadBrokenManifest(t *testing.T) {
	cases := []struct {
		name   string
		change func(m *tsxvendor.Manifest)
		want   string
	}{
		{"another hash", func(m *tsxvendor.Manifest) { m.Hash = "000000000000" }, "hash does not match"},
		{"no modules", func(m *tsxvendor.Manifest) { m.Modules = nil }, "no modules"},
		{"a module without a file", func(m *tsxvendor.Manifest) { m.Modules = append(m.Modules, "dayjs") }, "does not list dayjs.js"},
		{"unsorted", func(m *tsxvendor.Manifest) { slices.Reverse(m.Files); m.Hash = tsxvendor.Hash(m.Files) }, "unsorted"},
		{"a name that leaves the bundle", func(m *tsxvendor.Manifest) { m.Files[0].Name = "../x" }, "bad or unsorted"},
		{"a needed file is not listed", func(m *tsxvendor.Manifest) {
			m.Files = slices.DeleteFunc(m.Files, func(f tsxvendor.File) bool { return f.Name == "runtime.js" })
			m.Hash = tsxvendor.Hash(m.Files)
		}, "does not list runtime.js"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			contents := tsxvendortest.Contents()
			m := tsxvendortest.Manifest(contents)
			c.change(&m)
			wantError(t, tsxvendortest.FS(contents, m), c.want)
		})
	}
}

func withWrapper(page string) fstest.MapFS {
	contents := tsxvendortest.Contents()
	contents["wrapper.html"] = page
	return tsxvendortest.FS(contents, tsxvendortest.Manifest(contents))
}

func TestLoadBrokenWrapper(t *testing.T) {
	const runtime = `<script type="module" src="./vendor/runtime.js"></script>`
	replace := func(old, new string) string {
		if !strings.Contains(tsxvendortest.Wrapper, old) {
			t.Fatalf("the wrapper has no %q", old)
		}
		return strings.Replace(tsxvendortest.Wrapper, old, new, 1)
	}
	start := strings.Index(tsxvendortest.Wrapper, `<script type="importmap">`)
	importMap := tsxvendortest.Wrapper[start:strings.Index(tsxvendortest.Wrapper, runtime)]
	for name, c := range map[string]struct{ page, want string }{
		"empty":                {"", "wrapper.html"},
		"no title":             {replace("__ART_TITLE__", "x"), "__ART_TITLE__"},
		"no entry":             {replace("__ART_ENTRY__", "./index.tsx"), "__ART_ENTRY__"},
		"no tailwind switch":   {replace("__ART_TAILWIND__", "on"), "__ART_TAILWIND__"},
		"a placeholder twice":  {tsxvendortest.Wrapper + "__ART_TITLE__", "__ART_TITLE__"},
		"no root":              {replace(`<div id="root"></div>`, ""), `id="root"`},
		"no runtime":           {replace(runtime, ""), "runtime.js"},
		"no import map":        {replace(importMap, ""), "import map"},
		"another script":       {tsxvendortest.Wrapper + "<script>x</script>", "no other script"},
		"import map too late":  {replace(importMap+runtime, runtime+importMap), "after the runtime"},
		"import map not JSON":  {replace(`{"imports"`, `{imports`), "import map"},
		"a second React":       {replace(`"react-dom":"./vendor/react.js"`, `"react-dom":"./vendor/recharts.js"`), "does not point react-dom"},
		"a React module unset": {replace(`"react-dom/client":"./vendor/react.js"`, `"x":"./vendor/react.js"`), "react-dom/client"},
		"an extra mapping":     {replace(`{"imports":{`, `{"imports":{"dayjs":"./vendor/react.js",`), "not a React module"},
		"a CDN":                {tsxvendortest.Wrapper + `<link rel="stylesheet" href="https://cdn.example/x.css">`, "another server"},
		"an unknown file":      {tsxvendortest.Wrapper + `<link href="./vendor/gone.css">`, `"gone.css"`},
	} {
		t.Run(name, func(t *testing.T) { wantError(t, withWrapper(c.page), c.want) })
	}
}

// The wrapper of the source tree, without building the bundle.
func TestSourceWrapper(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "ccviewer", "tsxvendor", "wrapper.html"))
	if err != nil {
		t.Fatal(err)
	}
	load(t, withWrapper(string(page)))
}

// What `make vendor` built passes the check, so the app can start. This is also
// what shows that build.ts computes the hash as Hash does.
func TestEmbeddedBundle(t *testing.T) {
	b, err := tsxvendor.Load(tsxvendor.Dist())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.Modules, tsxvendortest.Modules) {
		t.Errorf("modules = %v", b.Modules)
	}
	for _, name := range []string{"react", "react-dom", "lucide-react", "recharts", "sucrase", "tailwindcss"} {
		if b.Versions[name] == "" {
			t.Errorf("no version of %s", name)
		}
	}
}
