package appcore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"devtools/core/artifacts"
)

func TestPathGrantsRevoke(t *testing.T) {
	dir := t.TempDir()
	one, two := filepath.Join(dir, "one.md"), filepath.Join(dir, "two.md")
	for _, p := range []string{one, two} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var g PathGrants
	g.Add([]string{one, two})
	if got, err := g.Check([]string{one, two}); err != nil || len(got) != 2 {
		t.Fatalf("granted: %v, %v", got, err)
	}
	// Revoking takes back one, whatever way the path is written, and ignores a
	// path that was never granted.
	g.Revoke([]string{filepath.Join(dir, ".", "one.md"), filepath.Join(dir, "never.md")})
	if _, err := g.Check([]string{one}); !errors.Is(err, artifacts.ErrBadPath) {
		t.Errorf("revoked path: %v", err)
	}
	if _, err := g.Check([]string{two}); err != nil {
		t.Errorf("the other path: %v", err)
	}
	// The zero value revokes nothing and does not panic.
	new(PathGrants).Revoke([]string{one})
}
