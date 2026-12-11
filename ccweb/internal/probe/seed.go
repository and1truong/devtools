//go:build probe

package probe

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"devtools/core/appcore"
	"devtools/core/artifacts"

	"ccweb/internal/services"
)

// seeds are the artifacts of the probe run: the folder of testdata/hostile
// they come from, the folders copied in with it, the id, the title and the
// class of the artifact.
var seeds = []struct {
	dir     string
	shared  bool
	slug    string
	title   string
	class   string
	pointer func(*Targets) *Target
}{
	{"html", true, "pw-hostile-html", "PW hostile page (HTML)", "html", func(t *Targets) *Target { return &t.HTML }},
	{"tsx", true, "pw-hostile-tsx", "PW hostile page (TSX)", "tsx", func(t *Targets) *Target { return &t.TSX }},
	{"notes", false, "pw-other-notes", "PW other artifact B (Markdown)", "notes", func(t *Targets) *Target { return &t.Notes }},
}

// Seed imports the hostile artifacts of dir (the layout of
// ccweb/testdata/hostile: html, tsx, notes and the files they share) into the
// artifact store of deps, the way a user's import does, and says where each
// lives. The files are copied to a staging folder first: the hostile pages get
// the shared probes next to their own index.
func Seed(ctx context.Context, deps *appcore.Deps, port int, dir string) (Targets, error) {
	t := Targets{AppOrigin: fmt.Sprintf("http://127.0.0.1:%d", port)}
	stage, err := os.MkdirTemp("", "ccweb-probe-seed-*")
	if err != nil {
		return t, err
	}
	defer os.RemoveAll(stage)
	for _, s := range seeds {
		root := filepath.Join(stage, s.slug)
		if err := copyDir(filepath.Join(dir, s.dir), root); err != nil {
			return t, err
		}
		if s.shared {
			if err := copyDir(filepath.Join(dir, "shared"), root); err != nil {
				return t, err
			}
		}
		created, err := deps.Artifacts.Create(ctx, artifacts.ArtifactCreate{Paths: []string{root}, Slug: s.slug, Title: s.title})
		if err != nil {
			return t, fmt.Errorf("seeding %s: %w", s.dir, err)
		}
		id := created.Artifact.ID
		*s.pointer(&t) = Target{
			ID: id, Class: s.class,
			Origin: services.ArtifactOrigin(deps.OriginKey, port, id),
			URL:    services.ArtifactURL(deps.OriginKey, port, id),
		}
	}
	return t, nil
}

// copyDir copies the files of src into dst, which is made.
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}
