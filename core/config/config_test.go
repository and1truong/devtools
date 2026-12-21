package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devtools/core/testenv"
)

func load(t *testing.T, d testenv.Dirs, yaml string, env map[string]string) (Config, error) {
	t.Helper()
	path := filepath.Join(d.Root, "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) string {
		if name == "CCV_CONFIG" {
			return path
		}
		return env[name]
	}
	return Load(d.Data, getenv, func() (string, error) { return d.Home, nil })
}

func TestDefaults(t *testing.T) {
	d := testenv.Isolate(t)
	none := func(string) string { return "" }
	c, err := Load(d.Data, none, func() (string, error) { return d.Home, nil })
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		DataDir:       d.Data,
		ConfigPath:    filepath.Join(d.Data, "config.yaml"),
		SessionsDir:   filepath.Join(d.Home, ".claude", "projects"),
		DBPath:        filepath.Join(d.Data, "ccviewer.sqlite"),
		DevinDB:       filepath.Join(d.Home, ".local", "share", "devin", "cli", "sessions.db"),
		DevinViewerDB: filepath.Join(d.Data, "ccviewer-devin.sqlite"),
		ArtifactsDir:  filepath.Join(d.Data, "artifacts"),
		InsightModel:  "haiku",
	}
	if c != want {
		t.Errorf("Load = %+v\nwant   %+v", c, want)
	}
	// Reading the config must not create the sessions directory.
	if _, err := os.Stat(c.SessionsDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sessions directory: %v", err)
	}
}

func TestEmptyFilesMeanDefaults(t *testing.T) {
	d := testenv.Isolate(t)
	for _, yaml := range []string{"", "\n", "# only a comment\n", "---\n", "prompts:\n"} {
		c, err := load(t, d, yaml, nil)
		if err != nil {
			t.Errorf("%q: %v", yaml, err)
			continue
		}
		if c.InsightModel != "haiku" || c.Prompts != (Prompts{}) {
			t.Errorf("%q: %+v", yaml, c)
		}
	}
}

func TestPrecedence(t *testing.T) {
	d := testenv.Isolate(t)
	fromFile := filepath.Join(d.Root, "from-file")
	fromEnv := filepath.Join(d.Root, "from-env")
	fileClaude := filepath.Join(d.Root, "file-claude")
	envClaude := filepath.Join(d.Root, "env-claude")
	yaml := "sessions_dir: " + fromFile + "\n" +
		"devin_db: " + fromFile + "\n" +
		"devin_viewer_db: " + filepath.Join(fromFile, "devin.sqlite") + "\n" +
		"trash_dir: " + fromFile + "\n" +
		"insight_model: file-model\n" +
		"claude_path: " + fileClaude + "\n" +
		"prompts:\n  summary: Sum it up.\n  learnings: '  '\n  suggest: |\n    Suggest.\n"

	t.Run("file over default", func(t *testing.T) {
		c, err := load(t, d, yaml, nil)
		if err != nil {
			t.Fatal(err)
		}
		if c.SessionsDir != fromFile || c.DevinDB != fromFile || c.DevinViewerDB != filepath.Join(fromFile, "devin.sqlite") ||
			c.TrashDir != fromFile || c.InsightModel != "file-model" || c.ClaudePath != fileClaude {
			t.Errorf("%+v", c)
		}
		if want := (Prompts{Summary: "Sum it up.", Suggest: "Suggest.\n"}); c.Prompts != want {
			t.Errorf("prompts = %+v, want %+v", c.Prompts, want)
		}
	})

	t.Run("environment over file", func(t *testing.T) {
		c, err := load(t, d, yaml, map[string]string{
			"CC_SESSIONS_DIR":    fromEnv,
			"CC_DEVIN_DB":        fromEnv,
			"CC_DEVIN_VIEWER_DB": filepath.Join(fromEnv, "devin.sqlite"),
			"CC_TRASH_DIR":       fromEnv,
			"CC_INSIGHT_MODEL":   "env-model",
			"CCV_CLAUDE_PATH":    envClaude,
			"CC_VIEWER_DB":       filepath.Join(fromEnv, "db.sqlite"),
			"CC_ARTIFACTS_DIR":   fromEnv,
		})
		if err != nil {
			t.Fatal(err)
		}
		if c.SessionsDir != fromEnv || c.DevinDB != fromEnv || c.DevinViewerDB != filepath.Join(fromEnv, "devin.sqlite") ||
			c.TrashDir != fromEnv || c.InsightModel != "env-model" ||
			c.DBPath != filepath.Join(fromEnv, "db.sqlite") || c.ArtifactsDir != fromEnv {
			t.Errorf("%+v", c)
		}
		// Decision C2: the claude path of the file comes before the variable.
		if c.ClaudePath != fileClaude {
			t.Errorf("claude path = %q", c.ClaudePath)
		}
	})

	t.Run("claude path from the environment without a file key", func(t *testing.T) {
		c, err := load(t, d, "", map[string]string{"CCV_CLAUDE_PATH": envClaude})
		if err != nil {
			t.Fatal(err)
		}
		if c.ClaudePath != envClaude {
			t.Errorf("claude path = %q", c.ClaudePath)
		}
	})

	t.Run("blank values are unset", func(t *testing.T) {
		c, err := load(t, d, "insight_model: '  '\ntrash_dir: ''\n", map[string]string{"CC_INSIGHT_MODEL": " "})
		if err != nil {
			t.Fatal(err)
		}
		if c.InsightModel != "haiku" || c.TrashDir != "" {
			t.Errorf("%+v", c)
		}
	})
}

func TestTildeIsTheHomeDirectory(t *testing.T) {
	d := testenv.Isolate(t)
	x := filepath.Join(d.Home, "x")

	// In YAML a ~ on its own is null, so only a quoted one is a path.
	for value, want := range map[string]string{"'~'": d.Home, "~/x": x, "~/x/": x, "~": ""} {
		c, err := load(t, d, "trash_dir: "+value+"\n", nil)
		if err != nil || c.TrashDir != want {
			t.Errorf("trash_dir: %s = %q, %v, want %q", value, c.TrashDir, err, want)
		}
	}
	c, err := load(t, d, "sessions_dir: ~/x\nclaude_path: ~/x\n", nil)
	if err != nil || c.SessionsDir != x || c.ClaudePath != x {
		t.Errorf("file: %+v, %v", c, err)
	}

	for value, want := range map[string]string{"~": d.Home, "~/x": x} {
		c, err := load(t, d, "", map[string]string{
			"CC_SESSIONS_DIR":  value,
			"CC_TRASH_DIR":     value,
			"CC_VIEWER_DB":     value,
			"CC_ARTIFACTS_DIR": value,
			"CCV_CLAUDE_PATH":  value,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []string{c.SessionsDir, c.TrashDir, c.DBPath, c.ArtifactsDir, c.ClaudePath} {
			if got != want {
				t.Errorf("environment %q = %q, want %q", value, got, want)
			}
		}
	}

	if err := os.WriteFile(filepath.Join(d.Home, "mine.yaml"), []byte("insight_model: mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := func() (string, error) { return d.Home, nil }
	getenv := func(name string) string {
		if name == "CCV_CONFIG" {
			return "~/mine.yaml"
		}
		return ""
	}
	c, err = Load(d.Data, getenv, home)
	if err != nil || c.ConfigPath != filepath.Join(d.Home, "mine.yaml") || c.InsightModel != "mine" {
		t.Errorf("CCV_CONFIG: %+v, %v", c, err)
	}

	// Without a home directory a ~ cannot be read.
	boom := errors.New("no home")
	if _, err := Load(d.Data, getenv, func() (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

// The Devin sessions of the app live in a database of their own, never in the
// one of Claude Code.
func TestDevinViewerDBMustDiffer(t *testing.T) {
	d := testenv.Isolate(t)
	db := filepath.Join(d.Root, "same.sqlite")
	_, err := load(t, d, "", map[string]string{"CC_VIEWER_DB": db, "CC_DEVIN_VIEWER_DB": db})
	if err == nil || !strings.Contains(err.Error(), "devin_viewer_db") {
		t.Errorf("error = %v", err)
	}
}

// A relative path would depend on where the app was started from.
func TestRelativePathsAreRefused(t *testing.T) {
	d := testenv.Isolate(t)
	t.Chdir(d.Root) // should one be accepted after all, it points into a temp dir

	for _, key := range []string{"sessions_dir", "devin_db", "devin_viewer_db", "trash_dir", "claude_path"} {
		for _, value := range []string{"rel", "./rel", "claude", "~other/x", "$HOME/x"} {
			_, err := load(t, d, key+": "+value+"\n", nil)
			want := key + ": must be an absolute path or start with ~/"
			if err == nil || !strings.Contains(err.Error(), "config file "+filepath.Join(d.Root, "config.yaml")+": "+want) {
				t.Errorf("%s: %s: error = %v", key, value, err)
			}
		}
	}

	// Also where another value wins over it.
	abs := filepath.Join(d.Root, "abs")
	if _, err := load(t, d, "trash_dir: rel\n", map[string]string{"CC_TRASH_DIR": abs}); err == nil {
		t.Error("an overridden trash_dir was accepted")
	}
	if _, err := load(t, d, "claude_path: "+abs+"\n", map[string]string{"CCV_CLAUDE_PATH": "claude"}); err == nil {
		t.Error("an overridden CCV_CLAUDE_PATH was accepted")
	}

	for _, name := range []string{"CC_SESSIONS_DIR", "CC_DEVIN_DB", "CC_DEVIN_VIEWER_DB", "CC_TRASH_DIR", "CC_VIEWER_DB", "CC_ARTIFACTS_DIR", "CCV_CLAUDE_PATH"} {
		_, err := load(t, d, "", map[string]string{name: "rel"})
		if err == nil || !strings.HasPrefix(err.Error(), name+": must be an absolute path") {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	getenv := func(name string) string {
		if name == "CCV_CONFIG" {
			return "config.yaml"
		}
		return ""
	}
	_, err := Load(d.Data, getenv, func() (string, error) { return d.Home, nil })
	if err == nil || !strings.HasPrefix(err.Error(), "CCV_CONFIG: must be an absolute path") {
		t.Errorf("CCV_CONFIG: error = %v", err)
	}
}

func TestStrict(t *testing.T) {
	d := testenv.Isolate(t)
	cases := []struct{ name, yaml, want string }{
		{"unknown top-level key", "sesions_dir: /x\n", "sesions_dir"},
		{"unknown prompt key", "prompts:\n  sumary: x\n", "sumary"},
		{"key in the wrong place", "summary: x\n", "summary"},
		{"unknown key with a null value", "extra:\n", "extra"},
		{"case matters", "Trash_Dir: /x\n", "Trash_Dir"},
		{"repeated key", "trash_dir: /a\ntrash_dir: /b\n", "trash_dir"},
		{"second document", "trash_dir: /a\n---\ntypo: 1\n", "one YAML document"},
		{"syntax error", "prompts: [unclosed\n", "yaml"},
		{"wrong type", "prompts: just text\n", "unmarshal"},
		{"not a mapping", "- a\n- b\n", "unmarshal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := load(t, d, c.yaml, nil)
			if err == nil {
				t.Fatalf("%q was accepted", c.yaml)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestUnreadableFileIsAnError(t *testing.T) {
	d := testenv.Isolate(t)
	if err := os.MkdirAll(filepath.Join(d.Data, "config.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	none := func(string) string { return "" }
	if _, err := Load(d.Data, none, func() (string, error) { return d.Home, nil }); err == nil {
		t.Fatal("a directory in place of config.yaml was accepted")
	}
}

func TestResolveDataDir(t *testing.T) {
	d := testenv.Isolate(t)
	asked := false
	userData := func() (string, error) { asked = true; return filepath.Join(d.Root, "system"), nil }

	got, err := ResolveDataDir(os.Getenv, userData)
	if err != nil || got != d.Data || asked {
		t.Errorf("with CCV_DATA_DIR: %q, %v, asked the system: %v", got, err, asked)
	}

	// A relative override is refused, not resolved against the working
	// directory, and the system is not asked instead.
	t.Setenv("CCV_DATA_DIR", filepath.Join("relative", "data"))
	if got, err := ResolveDataDir(os.Getenv, userData); err == nil || asked {
		t.Errorf("relative CCV_DATA_DIR: %q, %v, asked the system: %v", got, err, asked)
	}

	t.Setenv("CCV_DATA_DIR", "  ")
	got, err = ResolveDataDir(os.Getenv, userData)
	if err != nil || got != filepath.Join(d.Root, "system") {
		t.Errorf("without CCV_DATA_DIR: %q, %v", got, err)
	}

	boom := errors.New("no home")
	if _, err := ResolveDataDir(os.Getenv, func() (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

func TestPrivateDir(t *testing.T) {
	d := testenv.Isolate(t)
	existing := filepath.Join(d.Root, "existing")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{existing, filepath.Join(d.Root, "new", "nested")} {
		if err := PrivateDir(dir); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Errorf("%s has mode %o", dir, perm)
		}
	}
}
