package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"devtools/core/appcore"
	"devtools/core/sessions"
	"devtools/core/testenv"
	"devtools/core/tsxvendor"

	"ccweb/internal/server"
)

// syncBuffer is a bytes.Buffer that the server and the test may use at once.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeOpener struct {
	mu   sync.Mutex
	urls []string
	err  error
}

func (f *fakeOpener) Open(u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.urls = append(f.urls, u)
	return f.err
}

func (f *fakeOpener) opened() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.urls...)
}

// builtDist is a frontend bundle with the files startup asks for.
func builtDist() fs.FS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><title>CC Viewer</title>")},
		"main.js":    {Data: []byte("1")},
		"main.css":   {Data: []byte("a{}")},
	}
}

// testHost is a host on the isolated directories of testenv, with a fake
// opener, a loopback listener and the given environment on top.
func testHost(t *testing.T, env map[string]string) (host, *fakeOpener, *syncBuffer, *syncBuffer) {
	t.Helper()
	opener := &fakeOpener{}
	stdout, stderr := &syncBuffer{}, &syncBuffer{}
	return host{
		getenv: func(name string) string {
			if v, ok := env[name]; ok {
				return v
			}
			return os.Getenv(name)
		},
		home:            os.UserHomeDir,
		userData:        func() (string, error) { return "", errors.New("the real data directory was asked for") },
		vendor:          tsxvendor.Dist,
		dist:            builtDist(),
		trash:           sessions.MoverFunc(func(string) error { return errors.New("the real trash was used") }),
		opener:          opener,
		listen:          server.Listen,
		now:             time.Now,
		stdout:          stdout,
		stderr:          stderr,
		shutdownTimeout: 5 * time.Second,
	}, opener, stdout, stderr
}

// running is a serve call in a goroutine.
type running struct {
	cancel context.CancelFunc
	done   chan error
	dirs   testenv.Dirs
}

func start(t *testing.T, h host, dirs testenv.Dirs) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{cancel: cancel, done: make(chan error, 1), dirs: dirs}
	go func() { r.done <- serve(ctx, h) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.done:
		case <-time.After(10 * time.Second):
		}
	})
	return r
}

// launchURL waits for ccweb.url and returns what is in it.
func (r *running) launchURL(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-r.done:
			t.Fatalf("serve returned before it was ready: %v", err)
		default:
		}
		if data, err := os.ReadFile(filepath.Join(r.dirs.Data, urlFile)); err == nil && strings.HasSuffix(string(data), "\n") {
			// The server may not be accepting yet; the file comes first.
			return strings.TrimSpace(string(data))
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ccweb.url did not appear")
	return ""
}

// stop ends the run and returns what serve returned.
func (r *running) stop(t *testing.T) error {
	t.Helper()
	r.cancel()
	select {
	case err := <-r.done:
		r.done <- err // for the clean-up, which waits for the end too
		return err
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not return after the cancel")
		return nil
	}
}

// browser signs in with the launch URL and returns a function that calls RPC.
func signIn(t *testing.T, launch string) (base string, client *http.Client) {
	t.Helper()
	u, err := url.Parse(launch)
	if err != nil {
		t.Fatal(err)
	}
	base = u.Scheme + "://" + u.Host
	client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var resp *http.Response
	for range 100 { // the listener may still be coming up
		resp, err = client.Get(launch)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("/auth: %d", resp.StatusCode)
	}
	jar := resp.Cookies()
	if len(jar) != 1 || !jar[0].HttpOnly || jar[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookies: %v", jar)
	}
	client.Transport = cookieTransport{cookie: jar[0], origin: base}
	return base, client
}

// cookieTransport adds the cookie and the Origin a page's fetch sends.
type cookieTransport struct {
	cookie *http.Cookie
	origin string
}

func (c cookieTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.AddCookie(c.cookie)
	if r.Method == http.MethodPost {
		r.Header.Set("Origin", c.origin)
		if r.Header.Get("Content-Type") == "" {
			r.Header.Set("Content-Type", "application/json")
		}
	}
	return http.DefaultTransport.RoundTrip(r)
}

func rpcCall(t *testing.T, client *http.Client, base, method, body string) (int, string) {
	t.Helper()
	resp, err := client.Post(base+"/rpc/"+method, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func tokenOf(t *testing.T, launch string) string {
	t.Helper()
	u, err := url.Parse(launch)
	if err != nil || u.Query().Get("t") == "" {
		t.Fatalf("launch URL %q", launch)
	}
	return u.Query().Get("t")
}

func TestServeEndToEndInProcess(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, opener, stdout, stderr := testHost(t, map[string]string{"CCWEB_PORT": "0"})
	r := start(t, h, dirs)
	launch := r.launchURL(t)
	token := tokenOf(t, launch)

	// The file is private and holds the URL of a loopback port.
	info, err := os.Stat(filepath.Join(dirs.Data, urlFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("ccweb.url: %v %v", info, err)
	}
	if !strings.HasPrefix(launch, "http://127.0.0.1:") {
		t.Errorf("launch URL %q", launch)
	}
	if info, err := os.Stat(filepath.Join(dirs.Data, "uploads")); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("uploads: %v %v", info, err)
	}

	base, client := signIn(t, launch)
	code, body := rpcCall(t, client, base, "AppInfo/Get", "[]")
	var got struct {
		ItemsDir, Platform, Version string
	}
	if code != 200 || json.Unmarshal([]byte(body), &struct{}{}) != nil {
		t.Fatalf("AppInfo.Get: %d %s", code, body)
	}
	json.Unmarshal([]byte(strings.NewReplacer("itemsDir", "ItemsDir", "platform", "Platform", "version", "Version").Replace(body)), &got)
	if got.ItemsDir != filepath.Join(dirs.Artifacts, "items") || got.Platform == "" || got.Version == "" {
		t.Errorf("AppInfo.Get = %s", body)
	}
	// What is not a service is not there.
	if code, _ := rpcCall(t, client, base, "Nothing/List", "[]"); code != 404 {
		t.Errorf("Nothing.List: %d", code)
	}
	// Artifacts is: its list is empty, and [] is not null.
	if code, body := rpcCall(t, client, base, "Artifacts/List", "[]"); code != 200 || !strings.Contains(body, `"artifacts":[]`) {
		t.Errorf("Artifacts.List: %d %s", code, body)
	}
	// OpenExternal checks the link before the opener sees it.
	if code, _ := rpcCall(t, client, base, "AppInfo/OpenExternal", `["file:///etc/passwd"]`); code != 422 {
		t.Errorf("OpenExternal(file:): %d", code)
	}
	if code, _ := rpcCall(t, client, base, "AppInfo/OpenExternal", `["https://example.com/x"]`); code != 200 {
		t.Errorf("OpenExternal(https): %d", code)
	}

	if err := r.stop(t); err != nil {
		t.Fatalf("serve returned %v", err)
	}
	// The browser was opened with the launch URL, and then with the link.
	if urls := opener.opened(); len(urls) != 2 || urls[0] != launch || urls[1] != "https://example.com/x" {
		t.Errorf("opened %q", urls)
	}
	if _, err := os.Stat(filepath.Join(dirs.Data, urlFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ccweb.url after the shutdown: %v", err)
	}
	for name, out := range map[string]string{"stdout": stdout.String(), "stderr": stderr.String()} {
		if strings.Contains(out, token) {
			t.Errorf("%s holds the token", name)
		}
	}
	if !strings.Contains(stdout.String(), "ccweb: serving http://127.0.0.1:") || !strings.Contains(stdout.String(), dirs.Data) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestNoOpenSkipsTheBrowser(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, opener, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	r.launchURL(t)
	if err := r.stop(t); err != nil {
		t.Fatal(err)
	}
	if urls := opener.opened(); len(urls) != 0 {
		t.Errorf("opened %q", urls)
	}
}

func TestBrowserThatCannotOpenIsNotFatal(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, opener, _, stderr := testHost(t, map[string]string{"CCWEB_PORT": "0"})
	opener.err = errors.New("no default browser")
	r := start(t, h, dirs)
	launch := r.launchURL(t)
	signIn(t, launch)
	if err := r.stop(t); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "cannot open the browser") || strings.Contains(stderr.String(), tokenOf(t, launch)) {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// D1: random on the first run, then the same.
func TestPortIsSavedAndReused(t *testing.T) {
	dirs := testenv.Isolate(t)
	first := func() string {
		h, _, _, _ := testHost(t, map[string]string{"CCWEB_NO_OPEN": "1"})
		r := start(t, h, dirs)
		launch := r.launchURL(t)
		if err := r.stop(t); err != nil {
			t.Fatal(err)
		}
		return launch
	}
	a := first()
	port := mustPort(t, a)
	data, err := os.ReadFile(filepath.Join(dirs.Data, portFile))
	if err != nil || strings.TrimSpace(string(data)) != strconv.Itoa(port) {
		t.Fatalf("ccweb.port = %q, %v; serving on %d", data, err, port)
	}
	if info, _ := os.Stat(filepath.Join(dirs.Data, portFile)); info.Mode().Perm() != 0o600 {
		t.Errorf("ccweb.port mode %v", info.Mode())
	}
	if b := first(); mustPort(t, b) != port {
		t.Errorf("second run on port %d, first on %d", mustPort(t, b), port)
	}
	// CCWEB_PORT=0 is ephemeral and saves nothing.
	os.Remove(filepath.Join(dirs.Data, portFile))
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_NO_OPEN": "1", "CCWEB_PORT": "0"})
	r := start(t, h, dirs)
	r.launchURL(t)
	if err := r.stop(t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dirs.Data, portFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CCWEB_PORT=0 saved a port: %v", err)
	}
}

func mustPort(t *testing.T, launch string) int {
	t.Helper()
	u, err := url.Parse(launch)
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPortInUseIsFatalAndNamesTheSource(t *testing.T) {
	busy, err := server.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	p, _ := server.Port(busy)

	// From CCWEB_PORT.
	dirs := testenv.Isolate(t)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": strconv.Itoa(p)})
	err = serve(context.Background(), h)
	want := "port " + strconv.Itoa(p) + " is in use (from CCWEB_PORT); stop what uses it or set CCWEB_PORT"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	// From the saved port: no silent move to another one.
	if err := os.WriteFile(filepath.Join(dirs.Data, portFile), []byte(strconv.Itoa(p)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, _, _, _ = testHost(t, nil)
	err = serve(context.Background(), h)
	want = "port " + strconv.Itoa(p) + " is in use (from ccweb.port); stop what uses it or set CCWEB_PORT"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	// Nothing is left behind: not the launch URL, not the lock.
	if _, err := os.Stat(filepath.Join(dirs.Data, urlFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ccweb.url: %v", err)
	}
	h, _, _, _ = testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	r.launchURL(t)
	if err := r.stop(t); err != nil {
		t.Errorf("the locks were not released: %v", err)
	}
}

// Port 80 is what a browser leaves out of Host and location.port, so the app
// could not be served there: refused, not started half working.
func TestPort80IsRefused(t *testing.T) {
	testenv.Isolate(t)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "80"})
	listened := false
	h.listen = func(int) (net.Listener, error) { listened = true; return nil, errors.New("must not listen") }
	err := serve(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "must not be 80") || listened {
		t.Fatalf("err %v, listened %v", err, listened)
	}
}

func TestBadPortSettings(t *testing.T) {
	for _, v := range []string{"abc", "-1", "65536", "70000", "08080", " 80", "1.5"} {
		testenv.Isolate(t)
		h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": v})
		err := serve(context.Background(), h)
		if err == nil || !strings.Contains(err.Error(), "CCWEB_PORT must be a number from 0 to 65535") {
			t.Errorf("CCWEB_PORT=%q: %v", v, err)
		}
	}
}

func TestFrontendNotBuilt(t *testing.T) {
	for name, dist := range map[string]fs.FS{
		"placeholder": fstest.MapFS{"README.md": {Data: []byte("x")}},
		"no css":      fstest.MapFS{"index.html": {}, "main.js": {}},
		"empty":       fstest.MapFS{},
		"dir":         fstest.MapFS{"index.html": {}, "main.js": {}, "main.css/x": {}},
	} {
		dirs := testenv.Isolate(t)
		h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0"})
		h.dist = dist
		err := serve(context.Background(), h)
		if err == nil || err.Error() != "frontend not built: run make ccweb-web" {
			t.Errorf("%s: err = %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(dirs.Data, urlFile)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: ccweb.url exists", name)
		}
	}
}

func TestEmbeddedPlaceholderRefusesToStart(t *testing.T) {
	// Until W3 builds the bundle, the embedded directory holds only the
	// placeholder; startup refuses it. Once built, it must have the three files.
	dist := embeddedDist()
	for _, name := range []string{"index.html", "main.js", "main.css"} {
		if _, err := fs.Stat(dist, name); err != nil {
			if _, rerr := fs.Stat(dist, "README.md"); rerr != nil {
				t.Fatalf("the embedded bundle has neither %s nor the placeholder", name)
			}
			return
		}
	}
}

func TestUploadsLeftoversAreRemoved(t *testing.T) {
	dirs := testenv.Isolate(t)
	stale := filepath.Join(dirs.Data, "uploads", "deadbeef", "x")
	if err := os.MkdirAll(filepath.Dir(stale), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(stale, []byte("x"), 0o600)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	r.launchURL(t)
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a leftover upload survived: %v", err)
	}
	r.stop(t)
}

// An upload is the user's file in plain; it does not wait for the next start.
func TestUploadsAreRemovedAtShutdown(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	r.launchURL(t)
	file := filepath.Join(dirs.Data, "uploads", "0123456789abcdef", "r", "id_rsa")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.stop(t)
	if _, err := os.Stat(filepath.Join(dirs.Data, "uploads", "0123456789abcdef")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an upload survived the shutdown: %v", err)
	}
}

func TestStaleLaunchURLIsReplaced(t *testing.T) {
	dirs := testenv.Isolate(t)
	if err := os.MkdirAll(dirs.Data, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := "http://127.0.0.1:1/auth?t=STALE\n"
	if err := os.WriteFile(filepath.Join(dirs.Data, urlFile), []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	// The stale file is there at once; wait for the new one.
	deadline := time.Now().Add(20 * time.Second)
	var launch string
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(filepath.Join(dirs.Data, urlFile)); err == nil && !strings.Contains(string(data), "STALE") {
			launch = strings.TrimSpace(string(data))
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if launch == "" {
		t.Fatal("the stale launch URL was not replaced")
	}
	r.stop(t)
}

func TestSecondRunOpensTheFirst(t *testing.T) {
	dirs := testenv.Isolate(t)
	h1, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h1, dirs)
	launch := r.launchURL(t)

	h2, opener2, stdout2, _ := testHost(t, map[string]string{"CCWEB_PORT": "0"})
	if err := serve(context.Background(), h2); err != nil {
		t.Fatalf("the second run: %v", err)
	}
	if urls := opener2.opened(); len(urls) != 1 || urls[0] != launch {
		t.Errorf("opened %q", urls)
	}
	if got := stdout2.String(); got != "ccweb is already running; opened it in your browser.\n" {
		t.Errorf("stdout = %q", got)
	}
	// The first one is untouched.
	if _, err := os.Stat(filepath.Join(dirs.Data, urlFile)); err != nil {
		t.Errorf("the first run lost its launch URL: %v", err)
	}
	if err := r.stop(t); err != nil {
		t.Fatal(err)
	}
}

func TestSecondRunWithoutURLFileFails(t *testing.T) {
	dirs := testenv.Isolate(t)
	h1, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h1, dirs)
	r.launchURL(t)
	os.Remove(filepath.Join(dirs.Data, urlFile))

	h2, opener2, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0"})
	err := serve(context.Background(), h2)
	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("err = %v", err)
	}
	if len(opener2.opened()) != 0 {
		t.Error("the browser was opened")
	}
	r.stop(t)
}

// A ccweb.url nobody answers on is a leftover: another holder of the lock is
// not "ccweb is already running".
func TestStaleLaunchURLIsNotARunningServer(t *testing.T) {
	dirs := testenv.Isolate(t)
	h1, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h1, dirs)
	r.launchURL(t)
	// Something else holds the lock (here: the first run) and the file names a dead port.
	dead, err := server.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	deadPort := dead.Addr().(*net.TCPAddr).Port
	dead.Close()
	launch := "http://127.0.0.1:" + strconv.Itoa(deadPort) + "/auth?t=STALE\n"
	if err := os.WriteFile(filepath.Join(dirs.Data, urlFile), []byte(launch), 0o600); err != nil {
		t.Fatal(err)
	}
	h2, opener2, stdout2, _ := testHost(t, map[string]string{"CCWEB_PORT": "0"})
	err = serve(context.Background(), h2)
	if err == nil || !strings.Contains(err.Error(), "locked") || strings.Contains(stdout2.String(), "already running") {
		t.Errorf("err = %v, stdout %q", err, stdout2.String())
	}
	if len(opener2.opened()) != 0 {
		t.Error("the browser was opened")
	}
	r.stop(t)
}

// A lock other than the data directory's, held by another ccweb, is reported as
// that lock, even when a live launch URL is at hand.
func TestOtherLockIsNotARunningServer(t *testing.T) {
	dirs := testenv.Isolate(t)
	h1, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h1, dirs)
	launch := r.launchURL(t)

	// A second data directory over the same database file; its ccweb.url is live.
	other := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, urlFile), []byte(launch+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h2, opener2, stdout2, _ := testHost(t, map[string]string{
		"CCWEB_PORT": "0", "CCV_DATA_DIR": other, "CC_VIEWER_DB": dirs.DB,
	})
	err := serve(context.Background(), h2)
	var locked *appcore.LockedError
	if !errors.As(err, &locked) || locked.Path == filepath.Join(other, "ccviewer.lock") {
		t.Fatalf("err = %v", err)
	}
	if len(opener2.opened()) != 0 || strings.Contains(stdout2.String(), "already running") {
		t.Errorf("claimed a running server: %q", stdout2.String())
	}
	r.stop(t)
}

func TestOpenSubcommand(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, opener, stdout, stderr := testHost(t, nil)
	ctx := context.Background()

	if code := run(ctx, []string{"open"}, h); code != 1 || stderr.String() != "ccweb is not running\n" {
		t.Errorf("not running: %d %q", code, stderr.String())
	}
	// `ccweb open` only reads: not even the data directory is made for it.
	if _, err := os.Stat(dirs.Data); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ccweb open created %s: %v", dirs.Data, err)
	}
	if err := os.MkdirAll(dirs.Data, 0o700); err != nil {
		t.Fatal(err)
	}
	const launch = "http://127.0.0.1:4567/auth?t=SECRETTOKENVALUE"
	path := filepath.Join(dirs.Data, urlFile)
	os.WriteFile(path, []byte(launch+"\n"), 0o600)
	if code := run(ctx, []string{"open"}, h); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	if urls := opener.opened(); len(urls) != 1 || urls[0] != launch {
		t.Errorf("opened %q", urls)
	}
	// It never prints the URL.
	if strings.Contains(stdout.String(), "SECRETTOKENVALUE") || strings.Contains(stderr.String(), "SECRETTOKENVALUE") {
		t.Error("the token was printed")
	}
	// A file that is not a launch URL is not handed to the system.
	for _, bad := range []string{"file:///etc/passwd", "http://evil.com/x", "-a", ""} {
		os.WriteFile(path, []byte(bad+"\n"), 0o600)
		before := len(opener.opened())
		if code := run(ctx, []string{"open"}, h); code != 1 {
			t.Errorf("%q: code %d", bad, code)
		}
		if len(opener.opened()) != before {
			t.Errorf("%q reached the opener", bad)
		}
	}
	// Failures went to stderr only: no logs directory appeared.
	if _, err := os.Stat(filepath.Join(dirs.Data, "logs")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ccweb open made <data>/logs: %v", err)
	}
}

func TestUsage(t *testing.T) {
	h, _, _, stderr := testHost(t, nil)
	for _, args := range [][]string{{"bogus"}, {"serve", "extra"}, {"open", "x"}} {
		if code := run(context.Background(), args, h); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
	if !strings.Contains(stderr.String(), "usage: ccweb") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestFailuresAreRedactedAndLogged(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, _, _, stderr := testHost(t, nil)
	const secret = "sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789"
	reportFailure(h, errors.New("it broke with "+secret))
	if strings.Contains(stderr.String(), secret) || !strings.Contains(stderr.String(), "***") {
		t.Errorf("stderr = %q", stderr.String())
	}
	logs, err := os.ReadFile(filepath.Join(dirs.Data, "logs", logFile))
	if err != nil || strings.Contains(string(logs), secret) || !strings.Contains(string(logs), "cannot start: it broke") {
		t.Errorf("log = %q, %v", logs, err)
	}
	if info, _ := os.Stat(filepath.Join(dirs.Data, "logs", logFile)); info.Mode().Perm() != 0o600 {
		t.Errorf("log mode %v", info.Mode())
	}
}

// WR18 and the acceptance test of the slice: the real binary, on temp
// directories, with no browser.
func TestServeSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	// Built first, with the environment of the test run: the go command keeps
	// its caches under HOME, which the isolation below replaces.
	work := t.TempDir()
	bin := filepath.Join(work, "ccweb")

	// The placeholder bundle cannot start, so the binary is built with a
	// virtual bundle on top of it (go build -overlay): nothing is written into
	// the source tree.
	srcDist, err := filepath.Abs("frontend/dist")
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	for name, content := range map[string]string{"index.html": "<!doctype html>", "main.js": "1", "main.css": "a{}"} {
		file := filepath.Join(work, "overlay-"+name)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		replace[filepath.Join(srcDist, name)] = file
	}
	overlay := filepath.Join(work, "overlay.json")
	data, _ := json.Marshal(map[string]any{"Replace": replace})
	if err := os.WriteFile(overlay, data, 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-overlay", overlay, "-trimpath", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	dirs := testenv.Isolate(t)
	fakeBin := filepath.Join(work, "bin") // the PATH: nothing in it
	if err := os.Mkdir(fakeBin, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin)
	cmd.Dir = work
	cmd.Env = []string{
		"HOME=" + dirs.Home, "PATH=" + fakeBin, "TMPDIR=" + work,
		"CCV_DATA_DIR=" + dirs.Data, "CC_SESSIONS_DIR=" + dirs.Sessions, "CC_TRASH_DIR=" + dirs.Trash,
		"CC_ARTIFACTS_DIR=" + dirs.Artifacts, "CC_VIEWER_DB=" + dirs.DB, "CCV_CONFIG=" + dirs.Config,
		"CCWEB_PORT=0", "CCWEB_NO_OPEN=1",
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { cmd.Process.Kill() })

	urlPath := filepath.Join(dirs.Data, urlFile)
	var launch string
	deadline := time.Now().Add(30 * time.Second)
	for launch == "" && time.Now().Before(deadline) {
		select {
		case err := <-exited:
			t.Fatalf("ccweb exited early: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
		default:
		}
		if b, err := os.ReadFile(urlPath); err == nil && strings.HasSuffix(string(b), "\n") {
			launch = strings.TrimSpace(string(b))
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if launch == "" {
		t.Fatal("ccweb.url did not appear")
	}
	token := tokenOf(t, launch)
	base, client := signIn(t, launch)
	if code, body := rpcCall(t, client, base, "AppInfo/Get", "[]"); code != 200 || !strings.Contains(body, `"platform"`) {
		t.Fatalf("AppInfo.Get: %d %s", code, body)
	}
	// An unauthenticated request is refused.
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("GET / without the cookie: %d", resp.StatusCode)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("exit: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("ccweb did not exit after SIGTERM")
	}
	if _, err := os.Stat(urlPath); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ccweb.url after SIGTERM: %v", err)
	}
	for name, out := range map[string]string{"stdout": stdout.String(), "stderr": stderr.String()} {
		if strings.Contains(out, token) {
			t.Errorf("%s holds the token", name)
		}
	}
	if !strings.Contains(stdout.String(), "ccweb: serving http://127.0.0.1:") {
		t.Errorf("stdout = %q", stdout.String())
	}
	// Nothing outside the temporary directories: the home is untouched and the
	// isolated root holds only what the app makes.
	if entries, _ := os.ReadDir(dirs.Home); len(entries) != 0 {
		var found []string
		filepath.WalkDir(dirs.Home, func(p string, d fs.DirEntry, err error) error { found = append(found, p); return nil })
		t.Errorf("the home directory was written to: %v", found)
	}
	entries, _ := os.ReadDir(dirs.Root)
	for _, e := range entries {
		switch e.Name() {
		case "home", "data", "artifacts", "trash", "sessions":
		default:
			t.Errorf("unexpected %s in the sandbox", e.Name())
		}
	}
	// And the port it listened on is closed.
	if conn, err := net.DialTimeout("tcp", strings.TrimPrefix(base, "http://"), time.Second); err == nil {
		conn.Close()
		t.Error("the port is still open after the exit")
	}
}
