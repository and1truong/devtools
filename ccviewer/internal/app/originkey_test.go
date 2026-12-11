package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"devtools/core/appcore"
	"devtools/core/artifactfs"
	"devtools/core/artifacts"
	"devtools/core/config"
	"devtools/core/store"
	"devtools/core/testenv"
)

// R12: what the bindings tell a page about the app and its artifacts holds the
// key in no form, though it holds hosts made with it.
func TestOriginKeyInNoBindingResult(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	secret, err := db.OriginKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key, err := artifactfs.NewOriginKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(d.Artifacts, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	holder := &appcore.Holder{}
	holder.Publish(&appcore.Deps{
		Config:    config.Config{DataDir: d.Data, DBPath: d.DB, ArtifactsDir: d.Artifacts},
		Store:     db,
		Artifacts: artifacts.New(db.DB(), d.Artifacts, nil),
		OriginKey: key,
	})
	info := NewAppInfo(holder, NewWindows(false))
	service := NewArtifacts(holder, NewWindows(false))
	page := filepath.Join(d.Root, "notes.md")
	if err := os.WriteFile(page, []byte("# Notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var results []any
	add := func(result any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, result)
	}
	service.grants.Add([]string{page}) // as if the user had picked it
	add(info.Get())
	add(info.ArtifactURL("notes"))
	add(info.ArtifactURLs([]string{"notes", "other"}))
	add(service.Inspect(ctx, []string{page}))
	add(service.Create(ctx, artifacts.ArtifactCreate{Paths: []string{page}}))
	add(service.Get(ctx, "notes"))
	add(service.List(ctx))
	add(service.Source(ctx, "notes"))
	add(service.Trash(ctx, "notes"))
	add(service.ListTrash(ctx))
	add(service.Restore(ctx, "notes"))

	said, err := json.Marshal(results)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(said, []byte(key.Host("notes"))) {
		t.Fatal("no result holds a host: nothing was looked at")
	}
	// As JSON writes bytes, as text and as digits.
	numbers, err := json.Marshal([32]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	for name, form := range map[string][]byte{
		"raw":    secret,
		"hex":    []byte(hex.EncodeToString(secret)),
		"base64": []byte(base64.StdEncoding.EncodeToString(secret)),
		"URL64":  []byte(base64.RawURLEncoding.EncodeToString(secret)),
		"array":  numbers,
	} {
		if bytes.Contains(said, form) {
			t.Errorf("the key is in a result, %s", name)
		}
	}
}
