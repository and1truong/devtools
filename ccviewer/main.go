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
	"runtime"

	"github.com/egoist/mygo"

	"ccviewer/internal/app"
	"devtools/core/appcore"
	"devtools/core/artifactfs"
	"devtools/core/config"
	"devtools/core/redact"
	"devtools/core/sessions"
	"devtools/core/tsxvendor"
)

func main() {
	// Phase A: registration only.
	log.SetOutput(redact.Writer(os.Stderr))
	holder := &appcore.Holder{}
	// Here and not in startup: App.Run opens crash.log in PathLogs before the
	// app is ready.
	isolatePaths(os.Getenv, mygo.App.SetPath)
	// The same for the webview's storage, which SetPath does not move. A value
	// that startup is going to refuse counts too: it opens no window.
	_, overridden, _ := config.DataDirOverride(os.Getenv)
	windows := app.NewWindows(overridden)

	mygo.Intercept(app.RedactErrors)
	mygo.Bind(app.NewAppInfo(holder, windows), appcore.NewSessions(holder), appcore.NewProjects(holder), appcore.NewTags(holder),
		appcore.NewInsights(holder), app.NewArtifacts(holder, windows))
	// Nothing, except in e2e builds.
	if services := app.E2EServices(os.Getenv("MYGO_GENERATE") != ""); len(services) > 0 {
		mygo.Bind(services...)
	}
	// Before any window is created. It answers 503 until startup is done.
	if err := registerArtifactScheme(holder); err != nil {
		log.Fatal(err)
	}

	mygo.App.OnSecondInstance(func([]string, string) { windows.Focus() })
	mygo.App.OnQuit(func() { shutdown(holder) })
	mygo.App.WhenReady(func() {
		// Only macOS has a menu bar by default; elsewhere this would add one.
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(windows.Menu())
		}
		// Off the main thread, which has to keep running the event loop.
		go startup(context.Background(), nativeHost(windows), holder)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// registerArtifactScheme serves the files of artifacts. It must stay the only
// mygo.Protocol.Handle call: MyGo trusts a top-level page of every handled
// scheme (docs/plan/04-security.md R1). It does no I/O.
func registerArtifactScheme(holder *appcore.Holder) error {
	return mygo.Protocol.Handle(artifactfs.Scheme, artifactfs.Handler(holder.ArtifactSource))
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
func nativeHost(windows *app.Windows) host {
	return host{
		getenv:         os.Getenv,
		home:           os.UserHomeDir,
		vendor:         tsxvendor.Dist,
		systemTrash:    sessions.MoverFunc(mygo.Shell.TrashItem),
		userData:       func() (string, error) { return mygo.App.Path(mygo.PathUserData) },
		logDir:         func() (string, error) { return mygo.App.Path(mygo.PathLogs) },
		singleInstance: mygo.App.RequestSingleInstanceLock,
		dialog:         nativeDialog{},
		openMainWindow: windows.OpenMain,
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

// shutdown stops the insight runs, whose processes would outlive the app, and
// closes the database.
func shutdown(holder *appcore.Holder) {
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
