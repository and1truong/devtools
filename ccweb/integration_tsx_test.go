package main

// W7: TSX artifacts over the real wiring. A .tsx file or folder is uploaded,
// inspected (the sources the form's import analysis reads), created and
// served on its own artifact origin: the wrapper, the vendor bundle it loads
// and the sources. The output folder of tools/tsx-artifact imports like any
// folder and serves its own copy of the bundle. Whether the page then runs is
// checklist C16-C17 (the user, in the browsers).

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"devtools/core/tsxvendor"
)

// A component with the three kinds of import the form warns about: a package
// that is not in the vendor, a CSS file and a file that is not there.
const unsupportedTSX = `// @title Unsupported imports
import { useState } from "react";
import dayjs from "dayjs";
import "./style.css";
import { helper } from "./missing";
import { LineChart } from "recharts";

export default function App() {
  const [n] = useState(0);
  return <p>{dayjs().format()}{helper(n)}<LineChart /></p>;
}
`

// Inspect of an upload carries what the shared analyzer (createForm.ts,
// importWarnings) needs to show its warnings, and carries the same as the
// import of that file by path.
func TestUploadedTSXInspectsLikeItsPathImport(t *testing.T) {
	a := startApp(t, nil, nil)
	want := direct(t)
	ctx := context.Background()

	folder := tree(t, filepath.Join(t.TempDir(), "report"), map[string]string{
		"index.tsx":     unsupportedTSX,
		"lib/helper.ts": "export const helper = (n: number) => n;\n",
	})
	filePath := filepath.Join(t.TempDir(), "single.tsx")
	if err := os.WriteFile(filePath, []byte(unsupportedTSX), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ granted, local string }{
		"file":   {a.uploadFile("single.tsx", []byte(unsupportedTSX)), filePath},
		"folder": {a.uploadFolder(folder), folder},
	} {
		got := a.inspect(c.granted)
		direct, err := want.Inspect(ctx, []string{c.local})
		if err != nil {
			t.Fatal(name, err)
		}
		wantMap := asMap(t, direct)
		for _, field := range []string{"source", "name", "kind", "entry", "files", "fileCount", "size", "notes", "title", "sources", "sourcesOmitted", "tsxHead"} {
			if !reflect.DeepEqual(got[field], wantMap[field]) {
				t.Errorf("%s: Inspect %s = %v, by path %v", name, field, got[field], wantMap[field])
			}
		}
		if got["kind"] != "tsx" || got["entry"] != "index.tsx" {
			t.Errorf("%s: kind %v entry %v", name, got["kind"], got["entry"])
		}
		if got["sourcesOmitted"] != false || got["title"] != "Unsupported imports" {
			t.Errorf("%s: sourcesOmitted %v title %v", name, got["sourcesOmitted"], got["title"])
		}
		// The text is the upload's, so the warnings are about the user's imports.
		found := false
		for _, s := range got["sources"].([]any) {
			f := s.(map[string]any)
			if f["text"] == unsupportedTSX {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: sources lack the entry text: %v", name, got["sources"])
		}
		if name == "folder" && len(got["sources"].([]any)) != 2 {
			t.Errorf("folder: sources %v", got["sources"])
		}
	}
}

var vendorReference = regexp.MustCompile(`"(/_vendor/[^"]+)"`)

// A TSX file, once created, is served as its wrapper on its own host, and
// every module the wrapper names loads from that host.
func TestTSXArtifactServedThroughTheFullServer(t *testing.T) {
	a := startApp(t, nil, nil)
	created := a.ok("Artifacts.Create", map[string]any{"paths": []string{a.uploadFile("chart.tsx", []byte(unsupportedTSX))}})
	artifact := created["artifact"].(map[string]any)
	id := artifact["id"].(string)
	if artifact["kind"] != "tsx" || artifact["entry"] != "index.tsx" {
		t.Fatalf("artifact %v", artifact)
	}
	pageURL := a.ok("AppInfo.ArtifactURLs", []string{id})[id].(string)
	u, err := url.Parse(pageURL)
	if err != nil {
		t.Fatal(err)
	}

	resp, page := a.getHost(u.Host, u.Path, nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("wrapper: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'self' "+a.base {
		t.Errorf("CSP %q", got)
	}
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("a cookie")
	}
	if !strings.Contains(page, `content="./index.tsx"`) || !strings.Contains(page, "<title>Unsupported imports</title>") {
		t.Errorf("wrapper: %s", page)
	}
	// The vendor hash the wrapper names is the one this binary was built with.
	bundle, err := tsxvendor.Load(tsxvendor.Dist())
	if err != nil {
		t.Fatal(err)
	}
	refs := vendorReference.FindAllStringSubmatch(page, -1)
	if len(refs) < 5 {
		t.Fatalf("vendor references %v in %s", refs, page)
	}
	for _, m := range refs {
		if !strings.HasPrefix(m[1], "/_vendor/"+bundle.Hash+"/") {
			t.Errorf("reference %q is not of the bundle %s", m[1], bundle.Hash)
		}
		// Same host, no cookie, as the page's module graph asks.
		r, body := a.getHost(u.Host, m[1], nil)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "text/javascript; charset=utf-8" || len(body) == 0 {
			t.Errorf("%s: %d %q (%d bytes)", m[1], r.StatusCode, r.Header.Get("Content-Type"), len(body))
		}
	}
	// The entry is read by the runtime as text, from the same origin.
	if r, body := a.getHost(u.Host, "/a/"+id+"/index.tsx", nil); r.StatusCode != 200 || body != unsupportedTSX || r.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("entry: %d %q %q", r.StatusCode, r.Header.Get("Content-Type"), body)
	}
	// "Open in new window" of a TSX artifact is the same redirect as any.
	req, _ := http.NewRequest(http.MethodGet, a.base+"/open/artifact/"+id, nil)
	tab, err := a.client.Transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	tab.Body.Close()
	if tab.StatusCode != 303 || tab.Header.Get("Location") != pageURL {
		t.Errorf("tab: %d %q, want %q", tab.StatusCode, tab.Header.Get("Location"), pageURL)
	}
}

// The output folder of tools/tsx-artifact (index.html made of wrapper.html,
// the sources, vendor/ with the bundle) imports by upload as an HTML artifact
// and serves its own copy of the libraries from its own origin.
func TestTSXCLIOutputImportsByUpload(t *testing.T) {
	a := startApp(t, nil, nil)
	dist := tsxvendor.Dist()
	files := map[string]string{
		"index.tsx": "export default function App() { return <p>cli</p>; }\n",
	}
	wrapper, err := fs.ReadFile(dist, "wrapper.html")
	if err != nil {
		t.Fatal(err)
	}
	// output.ts wrapperPage: title, entry and tailwind filled in, ./vendor/ kept.
	files["index.html"] = strings.NewReplacer("__ART_TITLE__", "CLI page", "__ART_ENTRY__", "./index.tsx", "__ART_TAILWIND__", "on").Replace(string(wrapper))
	manifest, err := fs.ReadFile(dist, "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	files["vendor/manifest.json"] = string(manifest)
	for _, name := range []string{"wrapper.html", "react.js", "runtime.js", "tailwind.js", "recharts.js", "lucide-react.js"} {
		data, err := fs.ReadFile(dist, name)
		if err != nil {
			t.Fatal(err)
		}
		files["vendor/"+name] = string(data)
	}
	dir := tree(t, filepath.Join(t.TempDir(), "cli-artifact"), files)

	granted := a.uploadFolder(dir)
	want := direct(t)
	inspected := a.inspect(granted)
	byPath, err := want.Inspect(context.Background(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	wantMap := asMap(t, byPath)
	for _, field := range []string{"name", "kind", "entry", "fileCount", "size", "notes", "title"} {
		if !reflect.DeepEqual(inspected[field], wantMap[field]) {
			t.Errorf("Inspect %s = %v, by path %v", field, inspected[field], wantMap[field])
		}
	}
	if inspected["kind"] != "html" || inspected["entry"] != "index.html" {
		t.Fatalf("kind %v entry %v", inspected["kind"], inspected["entry"])
	}
	created := a.ok("Artifacts.Create", map[string]any{"paths": []string{granted}})
	artifactID := created["artifact"].(map[string]any)["id"].(string)

	pageURL := a.ok("AppInfo.ArtifactURLs", []string{artifactID})[artifactID].(string)
	u, _ := url.Parse(pageURL)
	resp, page := a.getHost(u.Host, u.Path, nil)
	if resp.StatusCode != 200 || !strings.Contains(page, `src="./vendor/runtime.js"`) {
		t.Fatalf("page: %d %s", resp.StatusCode, page)
	}
	// ./vendor/<name> resolves to /a/<id>/vendor/<name> on the same host.
	for _, name := range []string{"runtime.js", "react.js", "tailwind.js"} {
		r, body := a.getHost(u.Host, "/a/"+artifactID+"/vendor/"+name, nil)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "text/javascript; charset=utf-8" || body != files["vendor/"+name] {
			t.Errorf("vendor/%s: %d %q", name, r.StatusCode, r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" || !strings.Contains(r.Header.Get("Content-Security-Policy"), "frame-ancestors") {
			t.Errorf("vendor/%s: headers %v", name, r.Header)
		}
	}
}
