package macos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fake writes a command that records its argument list, one per line, and
// exits with status.
func fake(t *testing.T, status int, output string) (cmd, log string) {
	t.Helper()
	dir := t.TempDir()
	cmd, log = filepath.Join(dir, "fake"), filepath.Join(dir, "args")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\" >> '" + log + "'; done\n" +
		"printf '%s' '" + output + "'\nexit " + string(rune('0'+status)) + "\n"
	if err := os.WriteFile(cmd, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return cmd, log
}

func args(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func TestOpenerArgv(t *testing.T) {
	cmd, log := fake(t, 0, "")
	const url = "https://example.com/a b?x=$(touch pwned);y"
	if err := (Opener{Path: cmd}).Open(url); err != nil {
		t.Fatal(err)
	}
	// One argument, exactly the link: no shell reads it.
	if got := args(t, log); len(got) != 1 || got[0] != url {
		t.Fatalf("argv = %q", got)
	}
}

func TestOpenerRefusesWhatReadsAsOption(t *testing.T) {
	for _, url := range []string{"", "-a", "--help", "-https://example.com"} {
		cmd, log := fake(t, 0, "")
		if err := (Opener{Path: cmd}).Open(url); err == nil {
			t.Errorf("%q opened", url)
		}
		if got := args(t, log); got != nil {
			t.Errorf("%q reached the command: %q", url, got)
		}
	}
}

func TestOpenerFailure(t *testing.T) {
	cmd, _ := fake(t, 1, "no default application")
	err := (Opener{Path: cmd}).Open("https://example.com/")
	if err == nil || !strings.Contains(err.Error(), "no default application") {
		t.Fatalf("err = %v", err)
	}
	err = (Opener{Path: filepath.Join(t.TempDir(), "missing")}).Open("https://example.com/")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestTrashArgvIsTheAbsolutePath(t *testing.T) {
	cmd, log := fake(t, 0, "")
	path := filepath.Join(t.TempDir(), "-weird name $(x).jsonl")
	if err := (Trash{Path: cmd}).Move(path); err != nil {
		t.Fatal(err)
	}
	if got := args(t, log); len(got) != 1 || got[0] != path {
		t.Fatalf("argv = %q", got)
	}
}

func TestTrashRefusesRelativePaths(t *testing.T) {
	cmd, log := fake(t, 0, "")
	if err := (Trash{Path: cmd}).Move("rel/a.jsonl"); err == nil {
		t.Fatal("a relative path was trashed")
	}
	if got := args(t, log); got != nil {
		t.Fatalf("reached the command: %q", got)
	}
}

func TestTrashMissingCommandNamesTheEscape(t *testing.T) {
	err := (Trash{Path: filepath.Join(t.TempDir(), "missing")}).Move(filepath.Join(t.TempDir(), "a"))
	if err == nil || !strings.Contains(err.Error(), "not found") || !strings.Contains(err.Error(), "CC_TRASH_DIR") {
		t.Fatalf("err = %v", err)
	}
}

func TestTrashFailureIsRedacted(t *testing.T) {
	cmd, _ := fake(t, 1, "denied Bearer sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789")
	err := (Trash{Path: cmd}).Move(filepath.Join(t.TempDir(), "a"))
	if err == nil || strings.Contains(err.Error(), "abcdefghijklmnop") || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}
