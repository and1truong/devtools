//go:build probe

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func logs(t *testing.T, probes, denials string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"probes.log": probes, "denials.log": denials} {
		if err := os.WriteFile(filepath.Join(data, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReportExitCodes(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run(nil, &out, &errs); code != 2 || !strings.Contains(errs.String(), "usage") {
		t.Errorf("no argument: %d %q", code, errs.String())
	}
	errs.Reset()
	if code := run([]string{t.TempDir()}, &out, &errs); code != 2 {
		t.Errorf("no logs: %d %q", code, errs.String())
	}
	errs.Reset()
	// Logs with nothing in them: nothing was probed.
	if code := run([]string{logs(t, `{"kind":"start","appOrigin":"http://127.0.0.1:1"}`+"\n", "")}, &out, &errs); code != 2 || !strings.Contains(errs.String(), "no probe result") {
		t.Errorf("empty logs: %d %q", code, errs.String())
	}
	errs.Reset()
	if code := run([]string{logs(t, "garbage\n", "")}, &out, &errs); code != 2 || !strings.Contains(errs.String(), "probes.log") {
		t.Errorf("garbage: %d %q", code, errs.String())
	}
	// One result, everything else missing: a FAIL, in a table, exit 1; both the
	// sandbox and its data directory are accepted.
	probes := `{"kind":"start","appOrigin":"http://127.0.0.1:1"}` + "\n" +
		`{"t":"1","kind":"probe","browser":"Chrome","class":"html","name":"PW4","result":"error"}` + "\n"
	sandbox := logs(t, probes, "")
	for _, dir := range []string{sandbox, filepath.Join(sandbox, "data")} {
		out.Reset()
		errs.Reset()
		code := run([]string{dir}, &out, &errs)
		if code != 1 || !strings.Contains(out.String(), "Chrome") || !strings.Contains(out.String(), "FAIL") || !strings.Contains(out.String(), "PW4") {
			t.Errorf("%s: %d\n%s%s", dir, code, out.String(), errs.String())
		}
	}
}
