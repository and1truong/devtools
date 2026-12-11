package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
	"devtools/core/artifacts"
	"devtools/core/store"
	"devtools/core/testenv"
)

func TestArtifactsServiceImports(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &appcore.Holder{}
	service := NewArtifacts(holder, NewWindows(false))

	if _, err := service.Inspect(ctx, []string{"/x"}); err == nil || err.Error() != "starting" {
		t.Errorf("Inspect before startup: %v", err)
	}
	if _, err := service.Create(ctx, artifacts.ArtifactCreate{}); err == nil || err.Error() != "starting" {
		t.Errorf("Create before startup: %v", err)
	}

	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, dir := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(d.Artifacts, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	holder.Publish(&appcore.Deps{Artifacts: artifacts.New(db.DB(), d.Artifacts, nil)})

	page := filepath.Join(d.Root, "page.html")
	if err := os.WriteFile(page, []byte("<title>Page</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	service.open = func(mygo.OpenDialogOptions) ([]string, error) { return []string{page}, nil }
	if _, err := service.PickFiles(ctx, "file"); err != nil {
		t.Fatal(err)
	}
	inspected, err := service.Inspect(ctx, []string{page})
	if err != nil || inspected.Entry != "index.html" {
		t.Fatalf("%+v, %v", inspected, err)
	}
	created, err := service.Create(ctx, artifacts.ArtifactCreate{Paths: []string{page}})
	if err != nil || created.Artifact.ID != "page" {
		t.Fatalf("%+v, %v", created, err)
	}
	if list, err := service.List(ctx); err != nil || len(list.Artifacts) != 1 {
		t.Errorf("%+v, %v", list, err)
	}
}

func TestArtifactsPickFiles(t *testing.T) {
	service := NewArtifacts(&appcore.Holder{}, NewWindows(false))
	var asked []mygo.OpenDialogOptions
	var answer []string
	service.open = func(o mygo.OpenDialogOptions) ([]string, error) { // never the real dialog
		asked = append(asked, o)
		return answer, nil
	}
	// A cancelled dialog gives an empty list, not null.
	got, err := service.PickFiles(context.Background(), "file")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("cancel: %#v, %v", got, err)
	}
	answer = []string{"/chosen"}
	got, err = service.PickFiles(context.Background(), "folder")
	if err != nil || !slices.Equal(got, answer) {
		t.Errorf("folder: %q, %v", got, err)
	}
	if _, err := service.PickFiles(context.Background(), "save"); err == nil || err.Error() != "bad mode" {
		t.Errorf("bad mode: %v", err)
	}
	if len(asked) != 2 {
		t.Fatalf("%d dialogs", len(asked))
	}
	file, folder := asked[0], asked[1]
	if file.Directory || file.Multiple || !slices.Equal(file.Filters[0].Extensions, []string{"html", "htm", "md", "tsx", "jsx", "zip"}) {
		t.Errorf("file: %+v", file)
	}
	if !folder.Directory || folder.Multiple || folder.Filters != nil {
		t.Errorf("folder: %+v", folder)
	}
}
