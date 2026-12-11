package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
	"devtools/core/config"
	"devtools/core/projects"
	"devtools/core/testenv"
)

var fakeKey = "sk-ant-" + "api03-notARealKey"

func TestAppInfoWaitsForStartup(t *testing.T) {
	d := testenv.Isolate(t)
	holder := &appcore.Holder{}
	service := NewAppInfo(holder, NewWindows(false))

	if _, err := service.Get(); err == nil || err.Error() != "starting" {
		t.Fatalf("before publishing: %v", err)
	}
	holder.Publish(&appcore.Deps{Config: config.Config{ArtifactsDir: d.Artifacts}})
	info, err := service.Get()
	if err != nil {
		t.Fatal(err)
	}
	if info.ItemsDir != filepath.Join(d.Artifacts, "items") || info.Platform != runtime.GOOS {
		t.Errorf("info = %+v", info)
	}
}

func TestAppInfoArtifactURLs(t *testing.T) {
	holder := &appcore.Holder{}
	service := NewAppInfo(holder, NewWindows(false))
	// The addresses are made with the key that startup brings.
	if got, err := service.ArtifactURL("one"); err == nil || err.Error() != "starting" || got != "" {
		t.Errorf("before publishing: %q, %v", got, err)
	}
	holder.Publish(&appcore.Deps{OriginKey: testKey})
	one := ArtifactURL(runtime.GOOS, testKey, "one")
	if got, err := service.ArtifactURL("one"); err != nil || got != one {
		t.Errorf("%q, %v", got, err)
	}
	got, err := service.ArtifactURLs([]string{"one", "two"})
	if want := map[string]string{"one": one, "two": ArtifactURL(runtime.GOOS, testKey, "two")}; err != nil || !maps.Equal(got, want) {
		t.Errorf("%v, %v", got, err)
	}
	if got, err := service.ArtifactURLs(nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("%#v, %v", got, err)
	}
	for _, id := range []string{"", "new", "trash", "One", "../x", "a/b", "a?b", "a#b"} {
		if got, err := service.ArtifactURL(id); err == nil || got != "" {
			t.Errorf("%q: %q, %v", id, got, err)
		}
		if got, err := service.ArtifactURLs([]string{"one", id}); err == nil || got != nil {
			t.Errorf("%q: %v, %v", id, got, err)
		}
	}
}

// A link the app's own page asks for goes to the system without a question.
func TestAppInfoOpensExternal(t *testing.T) {
	windows := NewWindows(false)
	p := &fakePrompter{}
	windows.prompts = p // never the real browser
	service := NewAppInfo(&appcore.Holder{}, windows)
	for _, u := range []string{"https://example.invalid/a", "mailto:a@example.invalid"} {
		if err := service.OpenExternal(u); err != nil {
			t.Error(err)
		}
	}
	if want := []string{"open https://example.invalid/a", "open mailto:a@example.invalid"}; !slices.Equal(p.log(), want) {
		t.Errorf("%q", p.log())
	}
}

// Neither call reaches the application, which this test does not have.
func TestAppInfoRefuses(t *testing.T) {
	holder := &appcore.Holder{}
	windows := NewWindows(false)
	p := &fakePrompter{}
	windows.prompts = p // never the real browser
	service := NewAppInfo(holder, windows)
	if err := service.OpenWindow("/"); err == nil || err.Error() != "starting" {
		t.Errorf("a window before publishing: %v", err)
	}
	holder.Publish(&appcore.Deps{})
	if err := service.OpenWindow("https://example.com/"); err == nil {
		t.Error("a window was opened on a web page")
	}
	for _, u := range []string{"file:///etc/hosts", "artifact://files/a/x/", "/artifacts"} {
		if err := service.OpenExternal(u); err == nil {
			t.Errorf("%q was handed to the system", u)
		}
	}
	if got := p.log(); len(got) != 0 {
		t.Errorf("handed to the system: %q", got)
	}
}

func TestRedactErrors(t *testing.T) {
	call := mygo.CallInfo{Method: "Service.Method"}

	t.Run("result passes through", func(t *testing.T) {
		got, err := RedactErrors(context.Background(), call, func(context.Context) (any, error) { return "ok", nil })
		if got != "ok" || err != nil {
			t.Errorf("%v, %v", got, err)
		}
	})

	t.Run("error is redacted", func(t *testing.T) {
		_, err := RedactErrors(context.Background(), call, func(context.Context) (any, error) {
			return nil, errors.New("claude failed: " + fakeKey)
		})
		if err == nil || err.Error() != "claude failed: ***" {
			t.Errorf("error = %v", err)
		}
	})

	// The validation errors of the app name what the user typed; anything else
	// is masked, also around such an error.
	t.Run("a refused tag is named", func(t *testing.T) {
		tag := strings.Repeat("a", 41)
		_, err := RedactErrors(context.Background(), call, func(context.Context) (any, error) {
			_, err := projects.NormalizeTags([]string{tag})
			return nil, err
		})
		if want := `tag "` + tag + `" longer than 40 chars`; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %s", err, want)
		}
	})

	t.Run("a wrapped system error is masked", func(t *testing.T) {
		_, err := RedactErrors(context.Background(), call, func(context.Context) (any, error) {
			cause := &os.PathError{Op: "open", Path: "/tmp/" + fakeKey, Err: os.ErrPermission}
			return nil, fmt.Errorf("saving: %w", cause)
		})
		if err == nil || err.Error() != "saving: open /tmp/***: permission denied" {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("panic is recovered and redacted, also in the log", func(t *testing.T) {
		var logged bytes.Buffer
		log.SetOutput(&logged)
		defer log.SetOutput(os.Stderr)

		got, err := RedactErrors(context.Background(), call, func(context.Context) (any, error) {
			panic("boom " + fakeKey)
		})
		if got != nil || err == nil || err.Error() != "panic: boom ***" {
			t.Errorf("%v, %v", got, err)
		}
		if strings.Contains(logged.String(), "notARealKey") || !strings.Contains(logged.String(), "Service.Method") {
			t.Errorf("log = %q", logged.String())
		}
	})
}
