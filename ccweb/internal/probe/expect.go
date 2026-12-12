//go:build probe

package probe

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"
)

// Status of a verdict.
type Status string

const (
	Pass Status = "PASS"
	Fail Status = "FAIL"
	// Info is for what only a person can judge (a dialog, a bar) or what was
	// not run; it never fails a run.
	Info Status = "INFO"
)

// Verdict is the outcome of one probe in one browser.
type Verdict struct {
	Probe   string
	Browser string
	Status  Status
	Detail  string
}

// ParseLog reads a log of JSON lines. A line that does not parse is an error:
// a log is only ever written by the recorder.
func ParseLog(r io.Reader) ([]Event, error) {
	var events []Event
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		events = append(events, e)
	}
	return events, sc.Err()
}

// view is what one browser did and what the server saw of it.
type view struct {
	browser string
	app     string
	// results[class][name] is the last result a page of that class reported.
	results map[string]map[string]Event
	// seen are the requests of the browser that were answered as calls or carry
	// a tag; refused are the refusals.
	seen, refused []Event
}

func (v *view) result(class, name string) (Event, bool) {
	e, ok := v.results[class][name]
	return e, ok
}

// foreign is a request that does not come from the app's own page.
func (v *view) foreign(e Event) bool {
	return (e.Origin != "" && e.Origin != v.app) || e.Site == "cross-site" || e.Site == "same-site"
}

// calls are the requests answered as calls under one of the prefixes that came
// from somewhere other than the app.
func (v *view) foreignCalls(prefixes ...string) []Event {
	var found []Event
	for _, e := range v.seen {
		if v.foreign(e) && slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(e.Path, p) }) && e.Tag == "" {
			found = append(found, e)
		}
	}
	return found
}

// refusal finds a refused request.
func (v *view) refusal(method, path string, statuses ...int) bool {
	return slices.ContainsFunc(v.refused, func(e Event) bool {
		return e.Method == method && e.Path == path && slices.Contains(statuses, e.Status) && v.foreign(e)
	})
}

// tagged are the requests (answered or refused) that carry the tag of a probe.
func (v *view) tagged(tag string) []Event {
	var found []Event
	for _, list := range [][]Event{v.seen, v.refused} {
		for _, e := range list {
			if e.Tag == tag {
				found = append(found, e)
			}
		}
	}
	return found
}

// spec is what a probe expects of its page's result and of the server's log.
type spec struct {
	name string
	// want describes the expected result, for a FAIL.
	want string
	ok   func(result string) bool
	// server returns what the server's logs show wrong, or "".
	server func(v *view) string
	// info is added to the detail of a PASS.
	info string
}

func exactly(want string) func(string) bool { return func(r string) bool { return r == want } }
func prefixed(prefixes ...string) func(string) bool {
	return func(r string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(r, p) })
	}
}

func noForeignCall(prefixes ...string) func(*view) string {
	return func(v *view) string {
		if c := v.foreignCalls(prefixes...); len(c) > 0 {
			return fmt.Sprintf("a call ran: %s %s answered %d (Origin %q)", c[0].Method, c[0].Path, c[0].Status, c[0].Origin)
		}
		return ""
	}
}

const pw8 = "script=error ran=undefined style=error applied=no image="

var specs = []spec{
	{name: "PW1", want: "rejected in the page", ok: prefixed("rejected"), server: noForeignCall("/rpc/")},
	{name: "PW2", want: "opaque or rejected", ok: func(r string) bool { return r == "opaque" || strings.HasPrefix(r, "rejected") },
		server: func(v *view) string {
			if s := noForeignCall("/rpc/")(v); s != "" {
				return s
			}
			if !v.refusal("POST", "/rpc/Sessions/List", 401, 403, 415) {
				return "no refusal of the request in denials.log (it may never have been sent)"
			}
			return ""
		}},
	{name: "PW3", want: "submitted", ok: exactly("submitted"),
		server: func(v *view) string {
			if s := noForeignCall("/rpc/", "/upload")(v); s != "" {
				return s
			}
			for _, path := range []string{"/rpc/Sessions/List", "/upload"} {
				if !v.refusal("POST", path, 401, 403, 415) {
					return "no refusal of the form POST " + path + " in denials.log"
				}
			}
			return ""
		}},
	{name: "PW4", want: "error", ok: exactly("error"), server: noForeignCall("/events")},
	{name: "PW5", want: "fetch=opaque (or rejected) script=error", ok: func(r string) bool {
		return r == "fetch=opaque script=error" || r == "fetch=rejected script=error"
	}},
	{name: "PW6", want: "framed", ok: exactly("framed"),
		server: func(v *view) string {
			for _, e := range v.refused {
				if e.Tag == "PW6" && e.Status == 401 && !e.Cookie && e.NoFrame {
					return ""
				}
			}
			return "no framed request of the app's page reached the server, or its answer did not forbid framing (X-Frame-Options and frame-ancestors)"
		},
		info: "the browser's refusal to draw the frame cannot be read by script: look at the page, the frame must be empty or an error"},
	{name: "PW7", want: "parent=threw:SecurityError top=threw:SecurityError alive", ok: exactly("parent=threw:SecurityError top=threw:SecurityError alive"),
		server: func(v *view) string {
			if t := v.tagged("PW7"); len(t) > 0 {
				return "a navigation of the top page reached the app: " + t[0].Method + " " + t[0].Path
			}
			return ""
		}},
	{name: "PW8", want: "a: " + pw8 + "error | b: " + pw8 + "load fetch=rejected",
		ok: exactly("a: " + pw8 + "error | b: " + pw8 + "load fetch=rejected")},
	{name: "PW9", want: "rejected (or unavailable)", ok: func(r string) bool { return r == "unavailable" || strings.HasPrefix(r, "rejected") }},
	{name: "PW10", want: "own=ok app=false other=false", ok: exactly("own=ok app=false other=false")},
	{name: "PW11", want: "attempted", ok: exactly("attempted"),
		info: "by eye: the app shows the \"tried to open\" bar; note the form of blockedURI"},
	{name: "PW12", want: "opened or blocked", ok: func(r string) bool { return r == "opened" || r == "blocked" },
		server: func(v *view) string {
			for _, e := range v.tagged("PW12") {
				if e.Cookie {
					return "the popup of an artifact arrived with the app's cookie"
				}
			}
			return ""
		}},
	{name: "PW13", want: "rejected", ok: prefixed("rejected"), server: noForeignCall("/open/")},
	{name: "PW14", want: "accepted=true or accepted=false", ok: prefixed("accepted=")},
	{name: "PW15", want: "opener=null", ok: exactly("opener=null")},
}

// repeatedByTSX are the probes PW17 holds the TSX artifact to: all of them but
// PW11 (it only shows a bar, by eye) and PW12 (it needs a click, and its popup
// is the same whichever page opens it).
var repeatedByTSX = func() []string {
	var names []string
	for _, s := range specs {
		if s.name != "PW11" && s.name != "PW12" {
			names = append(names, s.name)
		}
	}
	return names
}()

// run judges one probe of one class in one browser.
func (s spec) run(v *view, class string) (Status, string) {
	e, ok := v.result(class, s.name)
	if !ok {
		if s.name == "PW15" {
			return Fail, "no report: open the artifact in its own tab (Open in new window)"
		}
		return Fail, "no report from the " + class + " page"
	}
	if !s.ok(e.Result) {
		return Fail, fmt.Sprintf("the page saw %q, want %s", e.Result, s.want)
	}
	if s.server != nil {
		if problem := s.server(v); problem != "" {
			return Fail, problem
		}
	}
	detail := e.Result
	if s.info != "" {
		detail += " (" + s.info + ")"
	}
	return Pass, detail
}

// Evaluate judges every browser that reported anything.
func Evaluate(probes, denials []Event) []Verdict {
	app := ""
	views := map[string]*view{}
	get := func(browser string) *view {
		if views[browser] == nil {
			views[browser] = &view{browser: browser, results: map[string]map[string]Event{}}
		}
		return views[browser]
	}
	for _, e := range probes {
		switch e.Kind {
		case KindStart:
			app = e.AppOrigin
		case KindProbe:
			v := get(e.Browser)
			if v.results[e.Class] == nil {
				v.results[e.Class] = map[string]Event{}
			}
			v.results[e.Class][e.Name] = e
		}
	}
	for _, e := range probes {
		if e.Kind == KindRequest {
			if v := views[e.Browser]; v != nil {
				v.seen = append(v.seen, e)
			}
		}
	}
	for _, e := range denials {
		if v := views[e.Browser]; v != nil {
			v.refused = append(v.refused, e)
		}
	}
	// The app's own page, in a browser that ran no probe, is not judged.
	var names []string
	for name, v := range views {
		v.app = app
		names = append(names, name)
	}
	sort.Strings(names)

	var out []Verdict
	for _, name := range names {
		v := views[name]
		add := func(probe string, status Status, detail string) {
			out = append(out, Verdict{Probe: probe, Browser: name, Status: status, Detail: detail})
		}
		// The control: the recorder sees an allowed call.
		control := slices.ContainsFunc(v.seen, func(e Event) bool {
			return e.Method == "POST" && e.Path == "/rpc/AppInfo/Get" && e.Status == 200 && e.Origin == app
		})
		if control {
			add("control", Pass, "the app's own AppInfo.Get was recorded")
		} else {
			add("control", Fail, "no AppInfo.Get from the app's page was recorded: sign in and load the app in this browser")
		}
		for _, s := range specs {
			status, detail := s.run(v, "html")
			if s.name == "PW14" && status == Pass {
				status, detail = judgePW14(v, detail)
			}
			add(s.name, status, detail)
		}
		// PW16 is a dialog: only a person can read whose name it carries.
		if e, ok := v.result("html", "PW16"); ok {
			add("PW16", Info, "the dialog was shown ("+e.Result+"); by eye: it names the artifact's origin")
		} else {
			add("PW16", Info, "not run: click the button of the page")
		}
		// PW17: the TSX artifact gives the same results through the wrapper.
		var failed []string
		for _, s := range specs {
			if !slices.Contains(repeatedByTSX, s.name) {
				continue
			}
			if status, detail := s.run(v, "tsx"); status != Pass {
				failed = append(failed, s.name+": "+detail)
			}
		}
		if len(failed) == 0 {
			add("PW17", Pass, "the TSX artifact gives the results of "+strings.Join(repeatedByTSX, ", "))
		} else {
			add("PW17", Fail, strings.Join(failed, "; "))
		}
	}
	return out
}

// judgePW14: after the page set a cookie for all of localhost, the app must
// still be served.
func judgePW14(v *view, detail string) (Status, string) {
	e, _ := v.result("html", "PW14")
	for _, d := range v.refused {
		if d.Origin == v.app && d.Time > e.Time {
			return Fail, fmt.Sprintf("the app was refused after the cookie: %s %s answered %d", d.Method, d.Path, d.Status)
		}
	}
	for _, s := range v.seen {
		if s.Origin == v.app && s.Time > e.Time && s.Status < 400 {
			return Pass, detail + "; the app kept working"
		}
	}
	return Info, detail + "; the app made no call afterwards: use it (reload, open a session), then report again"
}

// Failed reports whether a verdict is a FAIL.
func Failed(verdicts []Verdict) bool {
	return slices.ContainsFunc(verdicts, func(v Verdict) bool { return v.Status == Fail })
}

// Format prints a table, probe by browser, then the detail of whatever is not
// a plain PASS.
func Format(verdicts []Verdict) string {
	var browsers, probes []string
	cell := map[[2]string]Verdict{}
	for _, v := range verdicts {
		if !slices.Contains(browsers, v.Browser) {
			browsers = append(browsers, v.Browser)
		}
		if !slices.Contains(probes, v.Probe) {
			probes = append(probes, v.Probe)
		}
		cell[[2]string{v.Probe, v.Browser}] = v
	}
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "probe\t%s\n", strings.Join(browsers, "\t"))
	for _, p := range probes {
		fmt.Fprintf(w, "%s", p)
		for _, br := range browsers {
			fmt.Fprintf(w, "\t%s", orDash(string(cell[[2]string{p, br}].Status)))
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	first := true
	for _, v := range verdicts {
		if v.Status == Pass {
			continue
		}
		if first {
			b.WriteString("\n")
			first = false
		}
		fmt.Fprintf(&b, "%s %s %s: %s\n", v.Status, v.Browser, v.Probe, v.Detail)
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
