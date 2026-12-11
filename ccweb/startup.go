package main

// Phase B of the startup sequence (docs/ccweb/01-architecture.md section 3):
// everything that does I/O. The file system, the clock, the environment, the
// frontend bundle, the listener and the commands come in through host, so that
// tests run it without a browser or the real directories.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"devtools/core/appcore"
	"devtools/core/config"
	"devtools/core/redact"
	"devtools/core/sessions"

	"ccweb/internal/rpc"
	"ccweb/internal/server"
	"ccweb/internal/services"
)

// Files of the data directory.
const (
	urlFile  = "ccweb.url"
	portFile = "ccweb.port"
	logFile  = "ccweb.log"
)

// urlOpener opens a link with the system.
type urlOpener interface {
	Open(url string) error
}

// host is what the startup sequence needs from the system.
type host struct {
	getenv func(string) string
	home   func() (string, error)
	// userData is where the data lives when CCV_DATA_DIR is not set.
	userData func() (string, error)
	// vendor returns the TSX vendor bundle built into the program.
	vendor func() fs.FS
	// dist is the frontend bundle.
	dist fs.FS
	// trash takes the sessions that are trashed when no trash directory is
	// configured.
	trash  sessions.Mover
	opener urlOpener
	// listen opens the listener for a port (0: any).
	listen func(port int) (net.Listener, error)
	now    func() time.Time
	stdout io.Writer
	stderr io.Writer
	// shutdownTimeout is how long the server waits for calls to end.
	shutdownTimeout time.Duration
}

// userError is a failure whose message is shown as it is, without "ccweb:".
type userError string

func (e userError) Error() string { return string(e) }

// serve runs the server until ctx is done and returns nil after a clean
// shutdown.
func serve(ctx context.Context, h host) (err error) {
	hub := server.NewHub()
	holder := &appcore.Holder{}

	// 1. The data directory, its locks, configuration, database, artifact
	// directory and vendor bundle (ccviewer's steps 1 to 5).
	deps, err := appcore.Prepare(ctx, appcore.Env{
		Getenv:      h.getenv,
		Home:        h.home,
		UserData:    h.userData,
		Vendor:      h.vendor(),
		SystemTrash: h.trash,
		Progress:    hub.PublishInsight,
		Warn:        func(what string, err error) { logFailure(h, what, err) },
	})
	if err != nil {
		// Only the data-dir lock means a ccweb of this data dir, and only a
		// launch URL that something answers on proves it still runs: a lock
		// file of a crashed run is dropped by the system, but ccweb.url is not.
		// Any other lock (the database, the artifacts) is named by the error.
		var locked *appcore.LockedError
		if errors.As(err, &locked) && filepath.Base(locked.Path) == "ccviewer.lock" {
			if dir, derr := dataDirOf(h); derr == nil && locked.Path == filepath.Join(dir, "ccviewer.lock") {
				opened, oerr := openLaunchURL(h, true)
				if oerr != nil {
					return oerr
				}
				if opened {
					return nil
				}
			}
		}
		return err
	}
	dataDir := deps.Config.DataDir
	var launchFile string
	// The shutdown order of ccviewer: stop the insight runs, close the
	// database, remove the launch URL, then release the locks.
	defer func() {
		deps.Insights.Close()
		if cerr := deps.Store.Close(); cerr != nil {
			log.Printf("closing the database: %s", redact.String(cerr.Error()))
		}
		if launchFile != "" {
			os.Remove(launchFile)
		}
		// What was uploaded is the user's file, plain, and nothing imports it
		// once the server is gone: it does not wait for the next start.
		if rerr := os.RemoveAll(filepath.Join(dataDir, "uploads")); rerr != nil {
			log.Printf("removing the uploads: %s", redact.String(rerr.Error()))
		}
		if cerr := deps.Locks.Close(); cerr != nil {
			log.Printf("releasing the locks: %s", redact.String(cerr.Error()))
		}
	}()

	// 2. Leftovers of a crash.
	uploads := filepath.Join(dataDir, "uploads")
	if err := os.RemoveAll(uploads); err != nil {
		return fmt.Errorf("upload directory: %w", err)
	}
	if err := config.PrivateDir(uploads); err != nil {
		return fmt.Errorf("upload directory: %w", err)
	}

	// 3. The frontend.
	for _, name := range []string{"index.html", "main.js", "main.css"} {
		if info, err := fs.Stat(h.dist, name); err != nil || info.IsDir() {
			return errors.New("frontend not built: run make ccweb-web")
		}
	}

	// 4. The port.
	ln, err := listenOnPort(h, dataDir)
	if err != nil {
		return err
	}
	port, err := server.Port(ln)
	if err != nil {
		ln.Close()
		return err
	}

	// 5. The secrets and the launch URL.
	secrets, err := server.NewSecrets()
	if err != nil {
		ln.Close()
		return err
	}
	launchURL := secrets.LaunchURL(port)
	launchFile = filepath.Join(dataDir, urlFile)
	if err := writeLaunchURL(launchFile, launchURL); err != nil {
		launchFile = ""
		ln.Close()
		return fmt.Errorf("launch URL: %w", err)
	}

	// 6. Serve.
	holder.Publish(deps)
	// The release build has no probe (probe_off.go): wrap is nil.
	wrap, closeProbe, err := setupProbe(ctx, h, deps, dataDir, port)
	if err != nil {
		ln.Close()
		return err
	}
	defer closeProbe()
	grants := &appcore.PathGrants{}
	uploadStore := server.NewUploads(uploads, grants, h.now)
	dispatcher := rpc.New()
	if err := dispatcher.Register(services.Served(holder, port, h.opener, grants, uploadStore.Release)...); err != nil {
		ln.Close()
		return err
	}
	srv := server.New(server.Config{
		Port: port, Secrets: secrets, Dist: h.dist, RPC: dispatcher, Hub: hub,
		ArtifactSource: holder.ArtifactSource,
		Uploads:        uploadStore,
		OpenArtifact:   services.NewArtifactTabs(holder, port).URL,
		Wrap:           wrap,
	})
	// Uploads nothing imported go after an hour.
	sweepCtx, stopSweeping := context.WithCancel(ctx)
	defer stopSweeping()
	go uploadStore.SweepEvery(sweepCtx, uploadSweepEvery)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	// Never the token.
	fmt.Fprintf(h.stdout, "ccweb: serving http://%s:%d/ (data: %s).\n", server.Host, port, dataDir)
	if h.getenv("CCWEB_NO_OPEN") != "1" {
		if err := h.opener.Open(launchURL); err != nil {
			fmt.Fprintf(h.stderr, "ccweb: cannot open the browser (run ccweb open): %s\n", redact.String(err.Error()))
		}
	}

	// 7. Until a signal, then the shutdown.
	select {
	case <-ctx.Done():
	case err := <-served:
		return fmt.Errorf("server stopped: %w", err)
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), h.shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(stopCtx); err != nil {
		log.Printf("shutdown: %s", redact.String(err.Error()))
	}
	hub.Close()
	if err := <-served; err != nil && !errors.Is(err, server.ErrServerClosed) {
		return err
	}
	return nil
}

// uploadSweepEvery is how often uploads that nothing imported are looked for.
const uploadSweepEvery = 10 * time.Minute

// defaultHTTPPort is the port browsers omit from an http host name.
const defaultHTTPPort = 80

// listenOnPort picks the port (docs/ccweb/00-overview.md D1) and listens on it.
// CCWEB_PORT wins; else the port saved by the first run; else a free one, which
// is saved. A port in use is fatal: moving to another would lose the app's
// storage in the browser, which is keyed by origin.
func listenOnPort(h host, dataDir string) (net.Listener, error) {
	port, source, save := 0, "", false
	if v := h.getenv("CCWEB_PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 65535 || v != strconv.Itoa(n) {
			return nil, userError("CCWEB_PORT must be a number from 0 to 65535")
		}
		if n == defaultHTTPPort {
			// Browsers leave the port out of Host, Origin and location for it, so
			// no origin of the app (WR2, WR9) could name it.
			return nil, userError("CCWEB_PORT must not be 80: browsers leave the default port out of the host name")
		}
		port, source = n, "CCWEB_PORT"
	} else {
		saved := filepath.Join(dataDir, portFile)
		if data, err := os.ReadFile(saved); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && n > 0 && n <= 65535 && n != defaultHTTPPort {
				port, source = n, portFile
			} else {
				log.Printf("%s does not hold a port; choosing another", portFile)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %w", portFile, err)
		}
		save = port == 0
	}
	ln, err := h.listen(port)
	if err != nil {
		if port != 0 && errors.Is(err, syscall.EADDRINUSE) {
			return nil, userError(fmt.Sprintf("port %d is in use (from %s); stop what uses it or set CCWEB_PORT", port, source))
		}
		return nil, fmt.Errorf("cannot listen on port %d: %w", port, err)
	}
	if save {
		actual, err := server.Port(ln)
		if err == nil {
			err = os.WriteFile(filepath.Join(dataDir, portFile), []byte(strconv.Itoa(actual)+"\n"), 0o600)
		}
		if err != nil {
			ln.Close()
			return nil, fmt.Errorf("%s: %w", portFile, err)
		}
	}
	return ln, nil
}

// writeLaunchURL makes the file readable by the user only. A stale file of a
// crashed run goes first, and O_EXCL keeps a link planted in its place from
// being followed.
func writeLaunchURL(path, url string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, url+"\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// dataDirOf resolves the data directory without touching it.
func dataDirOf(h host) (string, error) {
	return config.ResolveDataDir(h.getenv, h.userData)
}

// openRunning is `ccweb open`: it opens the launch URL of the running server.
func openRunning(h host) error {
	opened, err := openLaunchURL(h, false)
	if err != nil {
		return err
	}
	if !opened {
		return userError("ccweb is not running")
	}
	return nil
}

// openLaunchURL opens the URL in <data>/ccweb.url, if the file exists, and
// reports whether it did. It never prints the URL.
//
// With live, a URL whose port nobody answers on is a leftover of a run that
// ended without removing it: that is not "running", and nothing is opened.
func openLaunchURL(h host, live bool) (bool, error) {
	dir, err := dataDirOf(h)
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(filepath.Join(dir, urlFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s: %w", urlFile, err)
	}
	url := strings.TrimSpace(string(data))
	if !strings.HasPrefix(url, "http://"+server.Host+":") || !appcore.ExternalURL(url) {
		return false, fmt.Errorf("%s does not hold a launch URL", urlFile)
	}
	if live {
		u, perr := neturl.Parse(url)
		if perr != nil {
			return false, nil
		}
		conn, derr := net.DialTimeout("tcp", u.Host, time.Second)
		if derr != nil {
			return false, nil
		}
		conn.Close()
	}
	if err := h.opener.Open(url); err != nil {
		return false, fmt.Errorf("cannot open the browser: %w", err)
	}
	fmt.Fprintln(h.stdout, "ccweb is already running; opened it in your browser.")
	return true, nil
}

// reportFailure prints why ccweb stops, redacted, and adds it to the log file
// of the data directory when that is known.
func reportFailure(h host, err error) {
	var user userError
	if errors.As(err, &user) {
		msg := redact.String(string(user))
		fmt.Fprintln(h.stderr, msg)
		appendToLog(h, msg)
		return
	}
	logFailure(h, "cannot start", err)
}

// reportOpenFailure prints why `ccweb open` stops, redacted, on standard error
// only: the command reads the data directory and creates nothing in it, so no
// <data>/logs/ccweb.log.
func reportOpenFailure(h host, err error) {
	var user userError
	if errors.As(err, &user) {
		fmt.Fprintln(h.stderr, redact.String(string(user)))
		return
	}
	fmt.Fprintf(h.stderr, "ccweb: cannot open: %s\n", redact.String(err.Error()))
}

// logFailure records what failed on standard error and in the log file. It
// returns the text as recorded, tokens masked.
func logFailure(h host, what string, cause error) string {
	msg := redact.String(cause.Error())
	fmt.Fprintf(h.stderr, "ccweb: %s: %s\n", what, msg)
	appendToLog(h, what+": "+msg)
	return msg
}

// appendToLog adds a line, already redacted, to <data>/logs/ccweb.log. The
// failure to write it is reported and nothing more.
func appendToLog(h host, line string) {
	dir, err := dataDirOf(h)
	if err != nil {
		return
	}
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logs, logFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s %s\n", h.now().Format(time.RFC3339), line)
	f.Close()
}
