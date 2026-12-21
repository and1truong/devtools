// Package config resolves the data directory, reads config.yaml strictly and
// merges it with the environment (docs/plan/02-architecture.md section 3.1).
//
// Nothing here runs at package initialization: callers decide when I/O
// happens (phase B of the startup sequence).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DefaultInsightModel is the Claude Code model alias used for insights.
const DefaultInsightModel = "haiku"

// Config is the effective configuration of one run. Every path is absolute.
type Config struct {
	DataDir     string
	ConfigPath  string
	SessionsDir string
	DBPath      string
	// DevinDB is the sessions database of the Devin CLI, read-only except to
	// hide a session; DevinViewerDB is the app's own database for the sessions
	// of Devin, which keeps them apart from those of Claude Code.
	DevinDB       string
	DevinViewerDB string
	ArtifactsDir  string
	// TrashDir is where trashed sessions are moved; "" means the OS trash.
	TrashDir string
	// ClaudePath is the configured claude executable; "" means auto-detect.
	ClaudePath   string
	InsightModel string
	// Prompts holds the overridden instructions; "" means the default.
	Prompts Prompts
}

// File is the content of config.yaml. Every key is optional and no other key
// is accepted.
type File struct {
	SessionsDir   string  `yaml:"sessions_dir"`
	DevinDB       string  `yaml:"devin_db"`
	DevinViewerDB string  `yaml:"devin_viewer_db"`
	TrashDir      string  `yaml:"trash_dir"`
	InsightModel  string  `yaml:"insight_model"`
	ClaudePath    string  `yaml:"claude_path"`
	Prompts       Prompts `yaml:"prompts"`
}

// Prompts are the instruction texts config.yaml can override.
type Prompts struct {
	Summary   string `yaml:"summary"`
	Learnings string `yaml:"learnings"`
	Suggest   string `yaml:"suggest"`
}

// DataDirOverride returns the directory CCV_DATA_DIR names, cleaned, and
// whether the variable is set (a blank value is not). It must be absolute: a
// relative one would depend on where the app was started from, and is an
// error. It does no I/O, so main() may call it.
func DataDirOverride(getenv func(string) string) (dir string, set bool, err error) {
	dir = getenv("CCV_DATA_DIR")
	if blank(dir) {
		return "", false, nil
	}
	if !filepath.IsAbs(dir) {
		return "", true, fmt.Errorf("data directory: CCV_DATA_DIR must be an absolute path, not %q", dir)
	}
	return filepath.Clean(dir), true, nil
}

// ResolveDataDir returns CCV_DATA_DIR, or else what userData returns. userData
// is only called without the override, as asking the system for the directory
// creates it.
func ResolveDataDir(getenv func(string) string, userData func() (string, error)) (string, error) {
	if dir, set, err := DataDirOverride(getenv); set {
		return dir, err
	}
	dir, err := userData()
	if err != nil {
		return "", fmt.Errorf("data directory: %w", err)
	}
	return filepath.Abs(dir)
}

// PrivateDir creates dir, with its parents, and makes it accessible to the
// user only.
func PrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

// Load reads CCV_CONFIG or <dataDir>/config.yaml and merges it with the
// environment and the defaults. A missing file means defaults. The
// environment wins over the file, except for the claude path, where the file
// comes first (decision C2). dataDir must be absolute. Every path of the file
// and of the environment goes through userPath, also one that another value
// overrides: a mistake must not be silently ignored.
func Load(dataDir string, getenv func(string) string, home func() (string, error)) (Config, error) {
	path, err := userPath("CCV_CONFIG", getenv("CCV_CONFIG"), home)
	if err != nil {
		return Config{}, err
	}
	path = first(path, filepath.Join(dataDir, "config.yaml"))
	file, err := readFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config file %s: %w", path, err)
	}
	for _, key := range []struct {
		name  string
		value *string
	}{
		{"sessions_dir", &file.SessionsDir},
		{"devin_db", &file.DevinDB},
		{"devin_viewer_db", &file.DevinViewerDB},
		{"trash_dir", &file.TrashDir},
		{"claude_path", &file.ClaudePath},
	} {
		if *key.value, err = userPath(key.name, *key.value, home); err != nil {
			return Config{}, fmt.Errorf("config file %s: %w", path, err)
		}
	}
	env := map[string]string{}
	for _, name := range []string{"CC_SESSIONS_DIR", "CC_DEVIN_DB", "CC_DEVIN_VIEWER_DB", "CC_TRASH_DIR", "CC_VIEWER_DB", "CC_ARTIFACTS_DIR", "CCV_CLAUDE_PATH"} {
		if env[name], err = userPath(name, getenv(name), home); err != nil {
			return Config{}, err
		}
	}

	sessions := first(env["CC_SESSIONS_DIR"], file.SessionsDir)
	if sessions == "" {
		if sessions, err = userPath("default sessions directory", "~/.claude/projects", home); err != nil {
			return Config{}, err
		}
	}
	devinDB := first(env["CC_DEVIN_DB"], file.DevinDB)
	if devinDB == "" {
		if devinDB, err = userPath("default Devin sessions database", "~/.local/share/devin/cli/sessions.db", home); err != nil {
			return Config{}, err
		}
	}
	dbPath := first(env["CC_VIEWER_DB"], filepath.Join(dataDir, "ccviewer.sqlite"))
	devinViewer := first(env["CC_DEVIN_VIEWER_DB"], file.DevinViewerDB, filepath.Join(dataDir, "ccviewer-devin.sqlite"))
	if devinViewer == dbPath {
		return Config{}, fmt.Errorf("devin_viewer_db must differ from the database: %s", dbPath)
	}

	return Config{
		DataDir:       dataDir,
		ConfigPath:    path,
		SessionsDir:   sessions,
		DBPath:        dbPath,
		DevinDB:       devinDB,
		DevinViewerDB: devinViewer,
		ArtifactsDir:  first(env["CC_ARTIFACTS_DIR"], filepath.Join(dataDir, "artifacts")),
		TrashDir:      first(env["CC_TRASH_DIR"], file.TrashDir),
		ClaudePath:    first(file.ClaudePath, env["CCV_CLAUDE_PATH"]),
		InsightModel:  first(getenv("CC_INSIGHT_MODEL"), file.InsightModel, DefaultInsightModel),
		Prompts: Prompts{
			Summary:   first(file.Prompts.Summary),
			Learnings: first(file.Prompts.Learnings),
			Suggest:   first(file.Prompts.Suggest),
		},
	}, nil
}

// userPath normalizes a path the user wrote under name, a key of config.yaml or
// a variable. A leading ~ stands for the home directory (no shell expands it
// here). What is then not absolute is refused, as CCV_DATA_DIR is: it would
// depend on where the app was started from. A blank value is "".
func userPath(name, value string, home func() (string, error)) (string, error) {
	if blank(value) {
		return "", nil
	}
	path := value
	if path == "~" || len(path) > 1 && path[0] == '~' && os.IsPathSeparator(path[1]) {
		h, err := home()
		if err != nil {
			return "", fmt.Errorf("%s: home directory: %w", name, err)
		}
		path = filepath.Join(h, path[1:])
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%s: must be an absolute path or start with ~/, not %q", name, value)
	}
	return filepath.Clean(path), nil
}

// readFile decodes the config file at path. Unknown keys at any level,
// repeated keys and a second document are errors: a typo must not be silently
// ignored (spec 01 section 3).
func readFile(path string) (File, error) {
	var f File
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) { // empty, or comments only
			return f, nil
		}
		return File{}, err
	}
	var rest yaml.Node
	if err := dec.Decode(&rest); !errors.Is(err, io.EOF) {
		if err != nil {
			return File{}, err
		}
		return File{}, errors.New("only one YAML document is allowed")
	}
	return f, nil
}

// first returns the first value that is not blank, or "".
func first(values ...string) string {
	for _, v := range values {
		if !blank(v) {
			return v
		}
	}
	return ""
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }
