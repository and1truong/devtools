// Command ccviewer is the CC Viewer desktop app.
//
// Startup has two phases (docs/plan/02-architecture.md section 2). `mygo
// generate` and `mygo build` execute main() to write the TypeScript client, so
// main(), init() functions and package-level variables do no I/O: they only
// register. Everything else is startup(), run once the application is ready.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"ccviewer/internal/app"
	"ccviewer/internal/config"
	"ccviewer/internal/redact"
)

func main() {
	// Phase A: registration only.
	log.SetOutput(redact.Writer(os.Stderr))
	holder := &app.Holder{}
	// Here and not in startup: App.Run opens crash.log in PathLogs before the
	// app is ready.
	isolatePaths(os.Getenv, mygo.App.SetPath)

	mygo.Intercept(app.RedactErrors)
	mygo.Bind(app.NewAppInfo(holder), app.NewSessions(holder), app.NewProjects(holder), app.NewTags(holder),
		app.NewInsights(holder))
	// The `artifact` scheme handler is registered here from S7b; it must
	// stay the only mygo.Protocol.Handle call.

	mygo.App.OnSecondInstance(func([]string, string) { focusMainWindow() })
	mygo.App.OnQuit(func() { shutdown(holder) })
	mygo.App.WhenReady(func() {
		// Off the main thread, which has to keep running the event loop.
		go startup(context.Background(), nativeHost(), holder)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// isolatePaths moves the directories MyGo itself writes to (window state, logs,
// caches) under CCV_DATA_DIR when that is set, so that a sandbox or test run
// leaves those of the real app alone. It does no I/O. A value that startup is
// going to refuse changes nothing.
func isolatePaths(getenv func(string) string, setPath func(mygo.PathName, string)) {
	dir, set, err := config.DataDirOverride(getenv)
	if !set || err != nil {
		return
	}
	setPath(mygo.PathUserData, dir)
	setPath(mygo.PathLogs, filepath.Join(dir, "logs"))
	setPath(mygo.PathCache, filepath.Join(dir, "cache"))
}

// nativeHost is the host of the running application.
func nativeHost() host {
	return host{
		getenv:         os.Getenv,
		home:           os.UserHomeDir,
		userData:       func() (string, error) { return mygo.App.Path(mygo.PathUserData) },
		logDir:         func() (string, error) { return mygo.App.Path(mygo.PathLogs) },
		singleInstance: mygo.App.RequestSingleInstanceLock,
		dialog:         nativeDialog{},
		openMainWindow: openMainWindow,
		quit:           mygo.App.Quit,
		exit:           os.Exit,
	}
}

type nativeDialog struct{}

func (nativeDialog) ShowError(title, detail string) {
	_, err := mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Message: title, Detail: detail})
	if err != nil {
		log.Printf("cannot show the error dialog: %v", err)
	}
}

// openMainWindow opens the window at "/". The navigation and window-open
// policies are applied to it from S7.
func openMainWindow() {
	mygo.NewWindow(mygo.WindowOptions{
		Title:     "CC Viewer",
		Width:     1200,
		Height:    800,
		MinWidth:  480,
		MinHeight: 360,
		URL:       "/",
	})
}

// focusMainWindow brings the oldest window forward, for a second launch. There
// is none yet while the first instance is still starting.
func focusMainWindow() {
	windows := mygo.Windows()
	if len(windows) == 0 {
		return
	}
	w := windows[0]
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	mygo.App.Focus()
}

// shutdown stops the insight runs, whose processes would outlive the app, and
// closes the database.
func shutdown(holder *app.Holder) {
	deps, err := holder.Get()
	if err != nil {
		return // quit before startup finished
	}
	deps.Insights.Close()
	if err := deps.Store.Close(); err != nil {
		log.Printf("closing the database: %v", err)
	}
	// Last: another process may take over from here.
	if err := deps.Locks.Close(); err != nil {
		log.Printf("releasing the locks: %v", err)
	}
}
