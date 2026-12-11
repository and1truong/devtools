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
	"devtools/core/appcore"
	"devtools/core/config"
	"devtools/core/redact"
	"devtools/core/sessions"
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
	// systemTrash takes the sessions that are trashed when no trash
	// directory is configured.
	systemTrash sessions.Mover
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
func startup(ctx context.Context, h host, holder *appcore.Holder) {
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

// prepare runs steps 1 to 5 (appcore.Prepare). The caller owns the locks of
// the result.
func prepare(ctx context.Context, h host) (*appcore.Deps, error) {
	return appcore.Prepare(ctx, appcore.Env{
		Getenv:      h.getenv,
		Home:        h.home,
		UserData:    h.userData,
		Vendor:      h.vendor(),
		SystemTrash: h.systemTrash,
		Progress:    app.ReportInsightProgress,
		Warn:        func(what string, err error) { logFailure(h, what, err) },
	})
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
