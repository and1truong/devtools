package main

// Phase B of the startup sequence (docs/plan/02-architecture.md section 2):
// everything that does I/O, run once the application is ready.

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"ccviewer/internal/app"
	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
	"ccviewer/internal/config"
	"ccviewer/internal/insights"
	"ccviewer/internal/projects"
	"ccviewer/internal/redact"
	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
	"ccviewer/internal/tsxvendor"
)

// errorDialog shows the reason the app cannot start.
type errorDialog interface {
	ShowError(title, detail string)
}

// host is what the startup sequence needs from the system, so that tests can
// run it without an application, a window or the real directories.
type host struct {
	getenv func(string) string
	home   func() (string, error)
	// vendor holds the TSX vendor bundle, the one built into the program.
	vendor func() fs.FS
	// userData is the system's data directory for the app.
	userData func() (string, error)
	logDir   func() (string, error)
	// singleInstance reports whether this is the only instance; otherwise
	// the other one has been asked to come forward. It is one per user,
	// whatever the data directory.
	singleInstance func() bool
	dialog         errorDialog
	openMainWindow func()
	quit           func()
	exit           func(code int)
}

// startup runs the sequence and either publishes the dependencies and opens
// the main window, or reports why it cannot and exits.
func startup(ctx context.Context, h host, holder *app.Holder) {
	// 0. A second launch of the app brings the first one forward. With an
	// overridden data directory this is a separate run (sandbox, test), which
	// must neither hand over to the user's app nor receive its launches. The
	// locks of prepare keep two processes off the same data either way.
	if _, overridden, _ := config.DataDirOverride(h.getenv); !overridden && !h.singleInstance() {
		h.quit()
		return
	}
	deps, err := prepare(ctx, h)
	if err != nil {
		fatal(h, err)
		return
	}
	// 6. Bindings and the artifact scheme become live.
	holder.Publish(deps)
	// 7.
	h.openMainWindow()
}

// prepare runs steps 1 to 5. The caller owns the locks of the result.
func prepare(ctx context.Context, h host) (_ *app.Deps, err error) {
	// 1. Data directory.
	dataDir, err := config.ResolveDataDir(h.getenv, h.userData)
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
	cfg, err := config.Load(dataDir, h.getenv, h.home)
	if err != nil {
		return nil, err
	}
	// The database and the artifacts can be outside the data directory
	// (CC_VIEWER_DB, CC_ARTIFACTS_DIR) and so shared between two of them:
	// each has its own lock, taken before anything touches it.
	if err := locks.lock(cfg.DBPath + ".lock"); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := locks.lock(filepath.Join(cfg.ArtifactsDir, ".lock")); err != nil {
		return nil, fmt.Errorf("artifact directory: %w", err)
	}
	// 3. Database.
	db, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, err
	}
	key, err := originKey(ctx, db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("database: %w", err)
	}
	// 4. Artifact directory.
	if err := prepareArtifactDir(cfg.ArtifactsDir); err != nil {
		db.Close()
		return nil, fmt.Errorf("artifact directory: %w", err)
	}
	// 5. The TSX vendor bundle and its wrapper page.
	vendor, err := tsxvendor.Load(h.vendor())
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("TSX vendor bundle: %w", err)
	}
	list := sessions.New(cfg.SessionsDir, db.DB(), app.SessionTrash(cfg.TrashDir))
	names := projects.New(db.DB(), list.ProjectRefs)
	// A tidying of what is shown, tried again at the next start: a full disk or
	// a database that cannot be written does not keep the app from opening.
	if err := names.NormalizeStoredTags(ctx); err != nil {
		logFailure(h, "session tags not normalized", err)
	}
	return &app.Deps{
		Config:   cfg,
		Store:    db,
		Sessions: list,
		Projects: names,
		// The claude executable is looked for when it is first needed.
		Insights: insights.New(db.DB(), list, names, insights.Options{
			ClaudePath: cfg.ClaudePath,
			Model:      cfg.InsightModel,
			Prompts:    cfg.Prompts,
			Progress:   app.ReportInsightProgress,
		}),
		// A TSX artifact may import what the vendor bundle holds.
		Artifacts: artifacts.New(db.DB(), cfg.ArtifactsDir, vendor.Modules),
		Vendor:    vendor,
		OriginKey: key,
		Locks:     locks,
	}, nil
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

// fatal logs the reason, shows it in a dialog and exits. Only phase B may use
// it: dialogs need the running application.
func fatal(h host, cause error) {
	msg := logFailure(h, "cannot start", cause)
	h.dialog.ShowError("CC Viewer could not start", msg)
	h.exit(1)
}

// logFailure records what failed and why, on standard error and in the log
// file. It returns the reason as it was recorded, with tokens masked.
func logFailure(h host, what string, cause error) string {
	msg := redact.String(cause.Error())
	log.Printf("%s: %s", what, msg)
	if err := appendLog(h.logDir, what+": "+msg); err != nil {
		log.Printf("cannot write the log file: %v", err)
	}
	return msg
}

// appendLog adds a line, already redacted, to ccviewer.log in the log
// directory.
func appendLog(logDir func() (string, error), line string) error {
	dir, err := logDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "ccviewer.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), line)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
