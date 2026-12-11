package appcore

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The cases are shared with the TypeScript check of the routes ccweb opens in
// tabs: one table, two implementations.
func TestCheckRoute(t *testing.T) {
	data, err := os.ReadFile("../testdata/check-route.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct{ Accept, Reject []string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Accept) < 5 || len(cases.Reject) < 10 {
		t.Fatalf("only %d and %d cases", len(cases.Accept), len(cases.Reject))
	}
	for _, route := range cases.Accept {
		if err := CheckRoute(route); err != nil {
			t.Errorf("%q: %v", route, err)
		}
	}
	// Too long for a table, and the line between 4096 and 4097.
	reject := append(slices.Clone(cases.Reject), "/"+strings.Repeat("a", maxRoute))
	for _, route := range reject {
		if err := CheckRoute(route); err == nil {
			t.Errorf("%q was accepted", route)
		}
	}
	if err := CheckRoute("/" + strings.Repeat("a", maxRoute-1)); err != nil {
		t.Errorf("a route of %d bytes: %v", maxRoute, err)
	}
}

func TestExternalURL(t *testing.T) {
	for _, u := range []string{
		"http://example.com/a?b=1",
		"https://example.com",
		"HTTPS://example.com",
		"mailto:someone@example.com",
	} {
		if !ExternalURL(u) {
			t.Errorf("%q is not external", u)
		}
	}
	for _, u := range []string{
		"",
		"/artifacts",
		"//example.com",
		"http:",
		"http:example.com",
		"mailto:",
		"mygo://localhost/",
		"artifact://h798552d3924a30ba/a/x/evil.html",
		"file:///etc/hosts",
		"about:blank",
		"data:text/html,x",
		"javascript:alert(1)",
		"blob:https://example.com/0000",
		"tel:123",
		"x-apple.systempreferences:",
		"-oProxyCommand=x",
	} {
		if ExternalURL(u) {
			t.Errorf("%q is external", u)
		}
	}
}
