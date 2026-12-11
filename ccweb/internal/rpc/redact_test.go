package rpc

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
)

const secretLike = "abcdefghijklmnopqrstuvwxyz0123456789"

func TestErrorsComeBackMasked(t *testing.T) {
	d, _ := newFake(t)
	w := call(t, d, "Fake", "Leaky", `[]`)
	if w.Code != 422 || strings.Contains(w.Body.String(), secretLike) || !strings.Contains(w.Body.String(), "***") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestPanicIsRecoveredAndMasked(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	d, _ := newFake(t)
	w := call(t, d, "Fake", "Panics", `[]`)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "panic: boom") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for name, text := range map[string]string{"body": w.Body.String(), "log": logs.String()} {
		if strings.Contains(text, secretLike) {
			t.Errorf("%s holds the secret: %s", name, text)
		}
	}
	if !strings.Contains(logs.String(), "panic in Fake.Panics") {
		t.Errorf("the panic was not logged: %s", logs.String())
	}
}

func TestPanicWhileEncodingTheResultIsAJSONError(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	d, _ := newFake(t)
	w := call(t, d, "Fake", "BadResult", `[]`)
	if w.Code != 500 || !strings.Contains(w.Header().Get("Content-Type"), "json") || !strings.Contains(w.Body.String(), "cannot encode the result") {
		t.Fatalf("%d %q %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	for name, text := range map[string]string{"body": w.Body.String(), "log": logs.String()} {
		if strings.Contains(text, secretLike) {
			t.Errorf("%s holds the secret: %s", name, text)
		}
	}
	if !strings.Contains(logs.String(), "cannot encode the result: panic: encode boom") {
		t.Errorf("the panic was not logged: %s", logs.String())
	}
}
