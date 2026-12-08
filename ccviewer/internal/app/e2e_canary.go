//go:build e2e

package app

// Test builds only (docs/plan/04-security.md R8 and section 4). E2ECanary is a
// bound method that a hostile page must never reach: every call is recorded in
// $CCV_DATA_DIR/canary.log. The route /__e2e/canary calls it once, which proves
// that a call from a trusted page is recorded.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
)

// E2ECanary is the bound canary.
type E2ECanary struct{}

var e2eLogMu sync.Mutex

func e2eRecord(file string, line any) error {
	dir := os.Getenv("CCV_DATA_DIR")
	if dir == "" {
		return errors.New("e2e: CCV_DATA_DIR is not set")
	}
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	e2eLogMu.Lock()
	defer e2eLogMu.Unlock()
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return errors.Join(err, f.Close())
}

// Hit records that it was called, and by the page of which window.
func (E2ECanary) Hit(ctx context.Context) error {
	line := map[string]any{"method": "E2ECanary.Hit"}
	if w := mygo.CallerWindow(ctx); w != nil {
		line["window"] = w.ID()
	}
	if p := mygo.CallerPage(ctx); p != nil {
		line["page"] = p.URL()
	}
	return e2eRecord("canary.log", line)
}

// The route /__e2e/canary. The frontend has no such route and shows the session
// list there; this script, which only test builds have, runs in the main frame
// only.
const e2eCanaryRoute = `if (location.pathname === "/__e2e/canary") window.mygo.call("E2ECanary.Hit").catch(() => {});`

func init() {
	e2eServices = []any{E2ECanary{}}
	e2ePreload = e2eCanaryRoute
	// A test's window may be behind others, where a page gets no animation
	// frames: the TSX runtime says it is ready after two.
	e2eThrottling = mygo.ThrottlingOff
	observePolicy = func(kind, url string, allowed bool) {
		if err := e2eRecord("policy.log", map[string]any{"kind": kind, "url": url, "allowed": allowed}); err != nil {
			log.Print(err)
		}
	}
}
