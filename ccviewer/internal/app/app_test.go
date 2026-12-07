package app

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"ccviewer/internal/config"
	"ccviewer/internal/testenv"
)

var fakeKey = "sk-ant-" + "api03-notARealKey"

func TestAppInfoWaitsForStartup(t *testing.T) {
	d := testenv.Isolate(t)
	holder := &Holder{}
	service := NewAppInfo(holder)

	if _, err := service.Get(); err == nil || err.Error() != "starting" {
		t.Fatalf("before publishing: %v", err)
	}
	holder.Publish(&Deps{Config: config.Config{ArtifactsDir: d.Artifacts}})
	info, err := service.Get()
	if err != nil {
		t.Fatal(err)
	}
	if info.ItemsDir != filepath.Join(d.Artifacts, "items") || info.Platform != runtime.GOOS {
		t.Errorf("info = %+v", info)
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
