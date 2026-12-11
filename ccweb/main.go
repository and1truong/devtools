// Command ccweb is CC Viewer as a local web app: a server on 127.0.0.1 of this
// Mac, used in a browser (docs/ccweb/).
//
// Usage:
//
//	ccweb [serve]   start the server and open the browser
//	ccweb open      open the running server in the browser again
//
// Startup has two phases, as ccviewer's: main(), init() functions and
// package-level variables do no I/O, they only parse and wire. Everything else
// is phase B (startup.go).
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"devtools/core/redact"
	"devtools/core/tsxvendor"

	"ccweb/internal/macos"
	"ccweb/internal/server"
)

func main() {
	// Phase A: no I/O.
	log.SetOutput(redact.Writer(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	code := run(ctx, os.Args[1:], nativeHost())
	stop()
	os.Exit(code)
}

// nativeHost is the host of the real process.
func nativeHost() host {
	return host{
		getenv: os.Getenv,
		home:   os.UserHomeDir,
		userData: func() (string, error) {
			dir, err := os.UserConfigDir()
			if err != nil {
				return "", err
			}
			return filepath.Join(dir, "ccweb"), nil
		},
		vendor:          tsxvendor.Dist,
		dist:            embeddedDist(),
		trash:           macos.Trash{Path: macos.TrashPath},
		opener:          macos.Opener{},
		listen:          server.Listen,
		now:             time.Now,
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		shutdownTimeout: 5 * time.Second,
	}
}

// run runs a subcommand and returns the exit code.
func run(ctx context.Context, args []string, h host) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	if len(args) > 0 {
		return usage(h.stderr)
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, h)
	case "open":
		err = openRunning(h)
	default:
		return usage(h.stderr)
	}
	if err != nil {
		if cmd == "open" {
			// A reader of the data directory: it writes nothing there, the log
			// included (docs/ccweb/01-architecture.md section 3).
			reportOpenFailure(h, err)
		} else {
			reportFailure(h, err)
		}
		return 1
	}
	return 0
}

func usage(w io.Writer) int {
	fmt.Fprintln(w, "usage: ccweb [serve | open]")
	return 2
}
