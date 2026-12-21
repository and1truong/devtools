package appcore

// Steps 1 to 5 of the startup sequence (docs/plan/02-architecture.md section
// 2), which both apps run: everything that needs the system but no window.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"devtools/core/artifactfs"
	"devtools/core/artifacts"
	"devtools/core/config"
	"devtools/core/devin"
	"devtools/core/insights"
	"devtools/core/projects"
	"devtools/core/redact"
	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/tsxvendor"
)

// Env is what Prepare needs from the system, so that tests can run it without
// an application or the real directories.
type Env struct {
	Getenv func(string) string
	Home   func() (string, error)
	// UserData is the system's data directory for the app.
	UserData func() (string, error)
	// Vendor holds the TSX vendor bundle, the one built into the program.
	Vendor fs.FS
	// SystemTrash takes the sessions that are trashed when no trash directory
	// is configured. It is required then.
	SystemTrash sessions.Mover
	// Progress hears when the generation of an insight starts or ends. It may
	// be nil.
	Progress func(insights.InsightProgress)
	// Warn records a problem that does not keep Prepare from finishing; the
	// error text is not redacted yet. The default logs it, redacted.
	Warn func(what string, err error)
}

// Prepare runs steps 1 to 5: the data directory and its locks, the
// configuration, the database, the artifact directory and the TSX vendor
// bundle. The caller owns the locks of the result. An error wraps ErrLocked
// when another process holds a lock.
func Prepare(ctx context.Context, env Env) (_ *Deps, err error) {
	// 1. Data directory.
	dataDir, err := config.ResolveDataDir(env.Getenv, env.UserData)
	if err != nil {
		return nil, err
	}
	if err := config.PrivateDir(dataDir); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	locks := &fileLocks{}
	defer func() {
		if err != nil {
			locks.Close()
		}
	}()
	if err := locks.lock(filepath.Join(dataDir, "ccviewer.lock")); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	// 2. Configuration.
	cfg, err := config.Load(dataDir, env.Getenv, env.Home)
	if err != nil {
		return nil, err
	}
	trash, err := sessionTrash(cfg.TrashDir, env.SystemTrash)
	if err != nil {
		return nil, err
	}
	// The database and the artifacts can be outside the data directory
	// (CC_VIEWER_DB, CC_ARTIFACTS_DIR) and so shared between two of them:
	// each has its own lock, taken before anything touches it.
	if err := locks.lock(cfg.DBPath + ".lock"); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := locks.lock(cfg.DevinViewerDB + ".lock"); err != nil {
		return nil, fmt.Errorf("Devin database: %w", err)
	}
	if err := locks.lock(filepath.Join(cfg.ArtifactsDir, ".lock")); err != nil {
		return nil, fmt.Errorf("artifact directory: %w", err)
	}
	// 3. Databases: the app's own (artifacts, and the sessions of Claude Code)
	// and the one of the Devin source.
	db, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, err
	}
	devinDB, err := store.Open(ctx, cfg.DevinViewerDB)
	if err != nil {
		db.Close()
		return nil, err
	}
	key, err := originKey(ctx, db)
	if err != nil {
		devinDB.Close()
		db.Close()
		return nil, fmt.Errorf("database: %w", err)
	}
	// 4. Artifact directory.
	if err := prepareArtifactDir(cfg.ArtifactsDir); err != nil {
		devinDB.Close()
		db.Close()
		return nil, fmt.Errorf("artifact directory: %w", err)
	}
	// 5. The TSX vendor bundle and its wrapper page.
	vendor, err := tsxvendor.Load(env.Vendor)
	if err != nil {
		devinDB.Close()
		db.Close()
		return nil, fmt.Errorf("TSX vendor bundle: %w", err)
	}
	opts := insights.Options{
		ClaudePath: cfg.ClaudePath,
		Model:      cfg.InsightModel,
		Prompts:    cfg.Prompts,
		Progress:   env.Progress,
	}
	claude := sourceOf(SourceClaude, db, sessions.New(cfg.SessionsDir, db.DB(), trash), opts)
	// The Devin CLI database is only read when a page asks for it: the app
	// opens without Devin installed.
	devinSessions := devin.Open(cfg.DevinDB)
	devinSrc := sourceOf(SourceDevin, devinDB, sessions.NewDevin(devinSessions, devinDB.DB()), opts)
	devinSrc.Devin = devinSessions
	// A tidying of what is shown, tried again at the next start: a full disk or
	// a database that cannot be written does not keep the app from opening.
	for _, s := range []*Source{claude, devinSrc} {
		if err := s.Projects.NormalizeStoredTags(ctx); err != nil {
			warn(env, "session tags not normalized", err)
		}
	}
	return &Deps{
		Config:    cfg,
		Sources:   map[string]*Source{SourceClaude: claude, SourceDevin: devinSrc},
		Store:     db,
		Artifacts: artifacts.New(db.DB(), cfg.ArtifactsDir, vendor.Modules),
		Vendor:    vendor,
		OriginKey: key,
		Locks:     locks,
	}, nil
}

// sourceOf builds the services of one source on its database.
func sourceOf(name string, db *store.Store, list *sessions.Service, opts insights.Options) *Source {
	names := projects.New(db.DB(), list.ProjectRefs)
	return &Source{
		Name:     name,
		Store:    db,
		Sessions: list,
		Projects: names,
		// The claude executable is looked for when it is first needed.
		Insights: insights.New(db.DB(), list, names, opts),
	}
}

// warn reports a problem that does not stop Prepare.
func warn(env Env, what string, cause error) {
	if env.Warn != nil {
		env.Warn(what, cause)
		return
	}
	log.Printf("%s: %s", what, redact.String(cause.Error()))
}

// sessionTrash is where trashed sessions go: into dir when one is configured,
// else to the system's trash.
func sessionTrash(dir string, system sessions.Mover) (sessions.Mover, error) {
	if dir != "" {
		return sessions.NewDirMover(dir), nil
	}
	if system == nil {
		return nil, errors.New("no way to move sessions to the trash")
	}
	return system, nil
}

// originKey is the secret of this installation that makes the origins of
// artifacts, made on the first run.
func originKey(ctx context.Context, db *store.Store) (artifactfs.OriginKey, error) {
	secret, err := db.OriginKey(ctx)
	if err != nil {
		return artifactfs.OriginKey{}, err
	}
	return artifactfs.NewOriginKey(secret)
}

// prepareArtifactDir creates items/ and an empty staging/ under dir.
func prepareArtifactDir(dir string) error {
	staging := filepath.Join(dir, "staging")
	// Leftovers of an interrupted import. RemoveAll does not follow
	// symlinks, even when staging is one.
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	for _, d := range []string{dir, filepath.Join(dir, "items"), staging} {
		if err := config.PrivateDir(d); err != nil {
			return err
		}
	}
	return nil
}
