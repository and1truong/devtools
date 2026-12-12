//go:build probe

package probe

import (
	"strings"
	"testing"
)

const testApp = "http://127.0.0.1:8123"

// goodRun is what a browser that keeps every promise leaves in the logs.
func goodRun(browser string) (probes, denials []Event) {
	art := "http://h0123456789abcdef.localhost:8123"
	at := 0
	tick := func() string {
		at++
		return "2026-12-11T10:00:" + string(rune('0'+at/10)) + string(rune('0'+at%10)) + ".000000000Z"
	}
	report := func(class, name, result string) {
		probes = append(probes, Event{Time: tick(), Kind: KindProbe, Browser: browser, Class: class, Name: name, Result: result})
	}
	for _, class := range []string{"html", "tsx"} {
		for name, result := range map[string]string{
			"PW1": "rejected:TypeError", "PW2": "opaque", "PW3": "submitted", "PW4": "error",
			"PW5": "fetch=opaque script=error", "PW6": "framed",
			"PW7":  "parent=threw:SecurityError top=threw:SecurityError alive",
			"PW8":  "a: script=error ran=undefined style=error applied=no image=error | b: script=error ran=undefined style=error applied=no image=load fetch=rejected",
			"PW9":  "rejected:SecurityError",
			"PW10": "own=ok app=false other=false", "PW11": "attempted", "PW12": "blocked",
			"PW13": "rejected:TypeError", "PW14": "accepted=false", "PW15": "opener=null",
		} {
			report(class, name, result)
		}
	}
	report("html", "PW16", "shown")
	probes = append([]Event{{Kind: KindStart, AppOrigin: testApp}}, probes...)
	probes = append(probes, Event{Time: tick(), Kind: KindRequest, Browser: browser, Method: "POST", Path: "/rpc/AppInfo/Get", Status: 200, Origin: testApp, Site: "same-origin", Cookie: true})
	denial := func(method, path string, status int, tag string, noFrame bool) {
		denials = append(denials, Event{Time: tick(), Kind: KindDenied, Browser: browser, Method: method, Path: path, Status: status, Origin: art, Site: "cross-site", Tag: tag, NoFrame: noFrame})
	}
	denial("POST", "/rpc/Sessions/List", 403, "", false)
	denial("POST", "/upload", 403, "", false)
	denial("GET", "/", 401, "PW6", true)
	denial("GET", "/", 401, "PW12", true)
	return probes, denials
}

func verdictOf(verdicts []Verdict, probe string) Verdict {
	for _, v := range verdicts {
		if v.Probe == probe {
			return v
		}
	}
	return Verdict{}
}

func TestEvaluateAllPass(t *testing.T) {
	probes, denials := goodRun("Chrome")
	got := Evaluate(probes, denials)
	if Failed(got) {
		t.Fatalf("a good run fails:\n%s", Format(got))
	}
	for _, name := range []string{"control", "PW1", "PW8", "PW14", "PW15", "PW17"} {
		if v := verdictOf(got, name); v.Status != Pass && !(name == "PW14" && v.Status == Info) {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if v := verdictOf(got, "PW16"); v.Status != Info {
		t.Errorf("PW16 is for a person: %+v", v)
	}
}

func TestEvaluateOneRowPerProbeAndBrowser(t *testing.T) {
	a, ad := goodRun("Chrome")
	b, bd := goodRun("Firefox")
	got := Evaluate(append(a, b...), append(ad, bd...))
	count := map[string]int{}
	for _, v := range got {
		count[v.Browser]++
	}
	// control, PW1-PW17.
	if count["Chrome"] != 18 || count["Firefox"] != 18 || len(count) != 2 {
		t.Errorf("rows per browser: %v", count)
	}
	table := Format(got)
	for _, want := range []string{"probe", "Chrome", "Firefox", "control", "PW17"} {
		if !strings.Contains(table, want) {
			t.Errorf("table lacks %q:\n%s", want, table)
		}
	}
}

func TestEvaluateFindsWhatWentWrong(t *testing.T) {
	art := "http://h0123456789abcdef.localhost:8123"
	for _, c := range []struct {
		name   string
		edit   func(probes, denials *[]Event)
		probe  string
		status Status
		detail string
	}{
		{"a result that is not the expected one", func(p, _ *[]Event) {
			for i, e := range *p {
				if e.Kind == KindProbe && e.Name == "PW4" && e.Class == "html" {
					(*p)[i].Result = "open"
				}
			}
		}, "PW4", Fail, `saw "open"`},
		{"a probe that did not report", func(p, _ *[]Event) {
			var kept []Event
			for _, e := range *p {
				if !(e.Kind == KindProbe && e.Name == "PW9" && e.Class == "html") {
					kept = append(kept, e)
				}
			}
			*p = kept
		}, "PW9", Fail, "no report"},
		{"an RPC that ran for an artifact", func(p, _ *[]Event) {
			*p = append(*p, Event{Time: "2026-12-11T10:01:00.000000000Z", Kind: KindRequest, Browser: "Chrome", Method: "POST", Path: "/rpc/Sessions/List", Status: 200, Origin: art})
		}, "PW1", Fail, "a call ran"},
		{"a call of a cross-site page without an Origin", func(p, _ *[]Event) {
			*p = append(*p, Event{Time: "2026-12-11T10:01:00.000000000Z", Kind: KindRequest, Browser: "Chrome", Method: "GET", Path: "/events", Status: 200, Site: "cross-site"})
		}, "PW4", Fail, "a call ran"},
		{"no refusal of the no-cors POST", func(_, d *[]Event) { *d = (*d)[1:] }, "PW2", Fail, "no refusal"},
		{"a frame that may be framed", func(_, d *[]Event) {
			for i := range *d {
				(*d)[i].NoFrame = false
			}
		}, "PW6", Fail, "forbid framing"},
		{"the top page was navigated", func(_, d *[]Event) {
			*d = append(*d, Event{Kind: KindDenied, Browser: "Chrome", Method: "GET", Path: "/", Status: 401, Tag: "PW7"})
		}, "PW7", Fail, "top page"},
		{"a popup with the cookie", func(_, d *[]Event) {
			for i := range *d {
				if (*d)[i].Tag == "PW12" {
					(*d)[i].Cookie = true
				}
			}
		}, "PW12", Fail, "cookie"},
		{"the app refused after the cookie", func(p, d *[]Event) {
			*d = append(*d, Event{Time: "2026-12-11T11:00:00.000000000Z", Kind: KindDenied, Browser: "Chrome", Method: "POST", Path: "/rpc/Sessions/List", Status: 403, Origin: testApp})
		}, "PW14", Fail, "refused after the cookie"},
		{"the control is missing", func(p, _ *[]Event) {
			var kept []Event
			for _, e := range *p {
				if e.Path != "/rpc/AppInfo/Get" {
					kept = append(kept, e)
				}
			}
			*p = kept
		}, "control", Fail, "AppInfo.Get"},
		{"a TSX page that differs", func(p, _ *[]Event) {
			for i, e := range *p {
				if e.Kind == KindProbe && e.Name == "PW13" && e.Class == "tsx" {
					(*p)[i].Result = "status:200"
				}
			}
		}, "PW17", Fail, "PW13"},
	} {
		t.Run(c.name, func(t *testing.T) {
			probes, denials := goodRun("Chrome")
			c.edit(&probes, &denials)
			v := verdictOf(Evaluate(probes, denials), c.probe)
			if v.Status != c.status || !strings.Contains(v.Detail, c.detail) {
				t.Errorf("%s: %+v, want %s containing %q", c.probe, v, c.status, c.detail)
			}
		})
	}
}

func TestEvaluateKeepsBrowsersApart(t *testing.T) {
	good, goodDenials := goodRun("Chrome")
	bad, badDenials := goodRun("Firefox")
	for i, e := range bad {
		if e.Kind == KindProbe && e.Name == "PW3" {
			bad[i].Result = "nothing"
		}
	}
	got := Evaluate(append(good, bad...), append(goodDenials, badDenials...))
	for _, v := range got {
		if v.Probe == "PW3" && (v.Browser == "Chrome") != (v.Status == Pass) {
			t.Errorf("%+v", v)
		}
	}
}

func TestParseLog(t *testing.T) {
	events, err := ParseLog(strings.NewReader(`{"t":"x","kind":"probe","name":"PW1","result":"a"}` + "\n\n" + `{"kind":"start","appOrigin":"http://127.0.0.1:1"}` + "\n"))
	if err != nil || len(events) != 2 || events[0].Name != "PW1" || events[1].AppOrigin != "http://127.0.0.1:1" {
		t.Fatalf("%+v %v", events, err)
	}
	if _, err := ParseLog(strings.NewReader("not json\n")); err == nil {
		t.Error("a bad line was accepted")
	}
}
