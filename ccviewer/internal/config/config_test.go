package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ccviewer/internal/testenv"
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
		DataDir:      d.Data,
		ConfigPath:   filepath.Join(d.Data, "config.yaml"),
		SessionsDir:  filepath.Join(d.Home, ".claude", "projects"),
		DBPath:       filepath.Join(d.Data, "ccviewer.sqlite"),
		ArtifactsDir: filepath.Join(d.Data, "artifacts"),
		InsightModel: "haiku",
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
	yaml := "sessions_dir: " + fromFile + "\n" +
		"trash_dir: " + fromFile + "\n" +
		"insight_model: file-model\n" +
		"claude_path: /file/claude\n" +
		"prompts:\n  summary: Sum it up.\n  learnings: '  '\n  suggest: |\n    Suggest.\n"

	t.Run("file over default", func(t *testing.T) {
		c, err := load(t, d, yaml, nil)
		if err != nil {
			t.Fatal(err)
		}
		if c.SessionsDir != fromFile || c.TrashDir != fromFile || c.InsightModel != "file-model" || c.ClaudePath != "/file/claude" {
			t.Errorf("%+v", c)
		}
		if want := (Prompts{Summary: "Sum it up.", Suggest: "Suggest.\n"}); c.Prompts != want {
			t.Errorf("prompts = %+v, want %+v", c.Prompts, want)
		}
	})

	t.Run("environment over file", func(t *testing.T) {
		c, err := load(t, d, yaml, map[string]string{
			"CC_SESSIONS_DIR":  fromEnv,
			"CC_TRASH_DIR":     fromEnv,
			"CC_INSIGHT_MODEL": "env-model",
			"CCV_CLAUDE_PATH":  "/env/claude",
			"CC_VIEWER_DB":     filepath.Join(fromEnv, "db.sqlite"),
			"CC_ARTIFACTS_DIR": fromEnv,
		})
		if err != nil {
			t.Fatal(err)
		}
		if c.SessionsDir != fromEnv || c.TrashDir != fromEnv || c.InsightModel != "env-model" ||
			c.DBPath != filepath.Join(fromEnv, "db.sqlite") || c.ArtifactsDir != fromEnv {
			t.Errorf("%+v", c)
		}
		// Decision C2: the claude path of the file comes before the variable.
		if c.ClaudePath != "/file/claude" {
			t.Errorf("claude path = %q", c.ClaudePath)
		}
	})

	t.Run("claude path from the environment without a file key", func(t *testing.T) {
		c, err := load(t, d, "", map[string]string{"CCV_CLAUDE_PATH": "/env/claude"})
		if err != nil {
			t.Fatal(err)
		}
		if c.ClaudePath != "/env/claude" {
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

	t.Run("relative paths become absolute", func(t *testing.T) {
		c, err := load(t, d, "", map[string]string{"CC_SESSIONS_DIR": "rel", "CC_TRASH_DIR": "bin"})
		if err != nil {
			t.Fatal(err)
		}
		if !filepath.IsAbs(c.SessionsDir) || !filepath.IsAbs(c.TrashDir) {
			t.Errorf("%+v", c)
		}
	})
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
