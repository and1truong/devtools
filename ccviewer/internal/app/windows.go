package app

import (
	"log"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo"
)

// Windows opens the app's own windows, the trusted ones that call the bound
// services, each with the navigation policies of policy.go.
type Windows struct {
	// session holds the webview storage of the windows; nil is the default
	// session of the app.
	session *mygo.Session

	mu   sync.Mutex
	open []*mygo.Window // oldest first; may hold closed ones
}

// NewWindows returns the window opener. It does no I/O.
//
// With isolateStorage the windows share a session that stays in memory: the
// webview keys what it keeps on disk (localStorage, caches) by the identity of
// the app, which SetPath does not move, so a run with its own data directory
// would otherwise read and write that of the user's app.
func NewWindows(isolateStorage bool) *Windows {
	w := &Windows{}
	if isolateStorage {
		w.session = mygo.NewEphemeralSession()
	}
	return w
}

// options are those of an app window. It has no URL: Open loads the page once
// the policies are in place.
func (ws *Windows) options() mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:     "CC Viewer",
		Width:     1200,
		Height:    800,
		MinWidth:  480,
		MinHeight: 360,
		Page:      mygo.PageOptions{Session: ws.session, PreloadScript: e2ePreload},
	}
}

// Open opens an app window at the route.
func (ws *Windows) Open(route string) error {
	if err := CheckRoute(route); err != nil {
		return err
	}
	w := mygo.NewWindow(ws.options())
	page := w.Page()
	page.OnWillNavigate(guardNavigation(runtime.GOOS))
	page.SetWindowOpenHandler(openHandler(openExternally))

	ws.mu.Lock()
	ws.open = append(ws.open, w)
	ws.mu.Unlock()
	return page.LoadURL(route)
}

// OpenMain opens the window the app starts with.
func (ws *Windows) OpenMain() {
	if err := ws.Open("/"); err != nil {
		log.Printf("opening the window: %v", err)
	}
}

// Focus brings the main window forward, for a second launch, or the oldest app
// window left once it is closed. There is none while the app is still
// starting.
func (ws *Windows) Focus() {
	ws.mu.Lock()
	all := slices.Clone(ws.open)
	ws.mu.Unlock()
	// Not under the lock: these wait for the main thread.
	all = slices.DeleteFunc(all, (*mygo.Window).IsDestroyed)
	if len(all) == 0 {
		return
	}
	w := all[0]
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	mygo.App.Focus()
}

// guardNavigation keeps the main frame on the app's pages.
func guardNavigation(goos string) func(*mygo.NavigateEvent) {
	return func(e *mygo.NavigateEvent) {
		allowed := AllowNavigation(goos, e.URL)
		observePolicy("navigate", e.URL, allowed)
		if !allowed {
			e.PreventDefault()
		}
	}
}

// openHandler answers window.open and target="_blank": never with a window.
// What ExternalURL allows goes to open.
func openHandler(open func(string)) func(mygo.WindowOpenRequest) *mygo.WindowOptions {
	return func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		external := ExternalURL(req.URL)
		observePolicy("open", req.URL, external)
		if external {
			open(req.URL)
		}
		return nil
	}
}

// openExternally does not wait: the handler runs on the main thread. The URL
// is not logged, as it may carry anything.
func openExternally(url string) {
	go func() {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			log.Print("cannot open a link with the system")
		}
	}()
}
