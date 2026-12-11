package app

// What a window may have the system do only after the user says so: open a
// link in the browser (docs/plan/04-security.md R3) and save a download (R11).
//
// MyGo does not say which frame asked, and cannot prove that a click did, so
// every such request of a window is asked about, whoever made it. App windows and
// artifact windows are alike in this.

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
)

// prompter asks the user and does what was agreed. Release builds use the
// system's dialogs and browser (prompt.go). Test builds have none of that: they
// record what was asked and answer Cancel (e2e_prompt.go).
type prompter interface {
	// confirmLink shows the question about url and reports whether the user
	// chose to open it.
	confirmLink(parent *mygo.Window, url string, question mygo.MessageOptions) (open bool)
	// saveAs asks where a download goes; ok is false when the user cancels.
	saveAs(parent *mygo.Window, defaultPath string) (path string, ok bool)
	// openExternal hands url to the system.
	openExternal(url string) error
}

// cancelPause is how long a window asks nothing after the user cancelled, so
// that a page cannot press a question on the user again and again.
const cancelPause = 3 * time.Second

// gate lets one question of a kind at a time through in a window.
type gate struct {
	now func() time.Time

	mu        sync.Mutex
	asking    bool
	cancelled time.Time // of the last Cancel
}

func newGate() *gate { return &gate{now: time.Now} }

// enter reports whether a question may be asked now. If so, leave must follow.
func (g *gate) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.asking || !g.cancelled.IsZero() && g.now().Sub(g.cancelled) < cancelPause {
		return false
	}
	g.asking = true
	return true
}

// leave ends a question, which the user answered with Cancel or not.
func (g *gate) leave(cancelled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asking = false
	if cancelled {
		g.cancelled = g.now()
	}
}

// openButton is the place of "Open" among the buttons of linkQuestion.
const openButton = 1

// The longest address and host shown in a question. DNS names are at most 253
// characters.
const (
	maxShownURL  = 500
	maxShownHost = 253
)

// linkQuestion is what the user is asked before link opens in the browser or
// the mail program: first where it goes, then the whole address. Cancel is the
// button of Return and Escape. The parent is left to the caller.
func linkQuestion(link string) mygo.MessageOptions {
	host := ""
	if u, err := url.Parse(link); err == nil {
		host = u.Host // without any user name before an "@"
		if u.Scheme == "mailto" {
			host = u.Opaque
		}
	}
	host, shown := printable(host), printable(link)
	// The end of a host says who owns it, the start of an address where it
	// goes.
	if len(host) > maxShownHost {
		host = "…" + host[len(host)-maxShownHost:]
	}
	if len(shown) > maxShownURL {
		shown = shown[:maxShownURL] + "…"
	}
	return mygo.MessageOptions{
		Type:          mygo.MessageQuestion,
		Message:       "Open this link in your browser?",
		Detail:        host + "\n\n" + shown,
		Buttons:       []string{"Cancel", "Open"},
		DefaultButton: 0,
	}
}

// printable is s with everything but visible ASCII percent-encoded, so that no
// line break, direction mark or look-alike letter can disguise an address.
func printable(s string) string {
	var out strings.Builder
	for _, b := range []byte(s) {
		if b > ' ' && b < 0x7f {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

// openHandler answers window.open and target="_blank": never with a window.
// What ExternalURL allows is asked about, and opens in the system only if the
// user chooses so. Everything else is dropped.
func openHandler(parent *mygo.Window, p prompter, g *gate) func(mygo.WindowOpenRequest) *mygo.WindowOptions {
	return func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		observePolicy("open", req.URL, appcore.ExternalURL(req.URL))
		askLink(parent, p, g, req.URL)
		return nil
	}
}

// askLink asks the user whether a link a window wants opened should open with
// the system, which it does only on that answer. A link that ExternalURL does
// not allow is dropped. It returns at once.
func askLink(parent *mygo.Window, p prompter, g *gate, link string) {
	if !appcore.ExternalURL(link) {
		return
	}
	// The URL is not logged, as it may carry anything.
	if !g.enter() {
		observePrompt("drop-link", link)
		log.Print("dropped a link request: a question is open or was just cancelled")
		return
	}
	// Not on the main thread, which the window policies run on.
	go func() {
		open := p.confirmLink(parent, link, linkQuestion(link))
		g.leave(!open)
		if !open {
			return
		}
		if err := p.openExternal(link); err != nil {
			log.Print("cannot open a link with the system")
		}
	}()
}

// downloadHandler has the user choose where a download goes. Without a listener
// MyGo saves it in the Downloads folder unasked. It runs on the main thread and
// has to decide before it returns; the dialog keeps the events going meanwhile.
func downloadHandler(parent *mygo.Window, p prompter, g *gate) func(*mygo.DownloadEvent) {
	return func(e *mygo.DownloadEvent) {
		if !g.enter() {
			observePrompt("drop-download", e.SuggestedName)
			log.Print("dropped a download: a question is open or was just cancelled")
			e.PreventDefault()
			return
		}
		// MyGo's own choice, where it has one, is the suggested name in the
		// Downloads folder.
		suggestion := e.Path
		if suggestion == "" {
			suggestion = e.SuggestedName
		}
		path, ok := p.saveAs(parent, suggestion)
		g.leave(!ok)
		if !ok || path == "" {
			e.PreventDefault()
			return
		}
		e.Path = path
	}
}
