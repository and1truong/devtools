package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// checker drives the spike server the way a browser would reach it, but with
// Go's client: every request goes to the listener's address and carries the
// Host header under test, so routing and headers are checked without DNS and
// without a browser.
type checker struct {
	run    *running
	addr   string
	client *http.Client
	out    io.Writer
	failed int
	passed int
	cors   []string
}

type reply struct {
	status  int
	header  http.Header
	body    []byte
	cookies []*http.Cookie
}

func newChecker(run *running, out io.Writer) *checker {
	addr := run.lns[0].Addr().String()
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	return &checker{
		run:  run,
		addr: addr,
		out:  out,
		client: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, "tcp4", addr)
				},
				DisableKeepAlives: true,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *checker) do(host, method, path string, hdr map[string]string) reply {
	req, err := http.NewRequest(method, "http://"+c.addr+path, nil)
	if err != nil {
		c.check("build request "+method+" "+path, false, "%v", err)
		return reply{}
	}
	req.Host = host
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		c.check(method+" "+host+path, false, "%v", err)
		return reply{}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	for k := range resp.Header {
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			c.cors = append(c.cors, k+" on "+host+path)
		}
	}
	return reply{status: resp.StatusCode, header: resp.Header, body: body, cookies: resp.Cookies()}
}

func (c *checker) check(name string, ok bool, format string, args ...any) {
	if ok {
		c.passed++
		fmt.Fprintf(c.out, "PASS  %s\n", name)
		return
	}
	c.failed++
	fmt.Fprintf(c.out, "FAIL  %s: %s\n", name, fmt.Sprintf(format, args...))
}

func (c *checker) status(name, host, method, path string, hdr map[string]string, want int) reply {
	r := c.do(host, method, path, hdr)
	c.check(name, r.status == want, "got %d, want %d", r.status, want)
	return r
}

// raw sends request bytes as they are and returns the status of the reply.
func (c *checker) raw(request string) (int, error) {
	conn, err := net.DialTimeout("tcp4", c.addr, 3*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		return 0, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func (c *checker) headerIs(name string, r reply, key, want string) {
	got := r.header.Get(key)
	c.check(name+": "+key, got == want, "got %q, want %q", got, want)
}

func (c *checker) runAll() {
	a := c.run.app
	port := c.run.port
	appH := a.appHost
	hostA := fmt.Sprintf("%s.localhost:%d", artifacts[0].Label, port)
	hostB := fmt.Sprintf("%s.localhost:%d", artifacts[1].Label, port)
	pathA := "/a/alpha/"

	// WR2: the Host header decides everything.
	badHosts := map[string]string{
		"other port":          fmt.Sprintf("127.0.0.1:%d", port+1),
		"localhost":           fmt.Sprintf("localhost:%d", port),
		"evil.com":            fmt.Sprintf("evil.com:%d", port),
		"trailing dot":        fmt.Sprintf("%s.localhost.:%d", artifacts[0].Label, port),
		"15 hex":              fmt.Sprintf("h0000000000000aa.localhost:%d", port),
		"17 hex":              fmt.Sprintf("h000000000000000aa.localhost:%d", port),
		"artifact no port":    artifacts[0].Label + ".localhost",
		"app host no port":    "127.0.0.1",
		"artifact other port": fmt.Sprintf("%s.localhost:%d", artifacts[0].Label, port+1),
	}
	for name, h := range badHosts {
		r := c.status("421 for Host "+name+" ("+h+")", h, "GET", "/", nil, http.StatusMisdirectedRequest)
		c.check("421 body is empty for "+name, len(r.body) == 0, "%d bytes", len(r.body))
	}
	status, err := c.raw("GET / HTTP/1.1\r\nHost: \r\nConnection: close\r\n\r\n")
	c.check("empty Host is refused (400 or 421)", err == nil && (status == 400 || status == 421), "status %d err %v", status, err)
	status, err = c.raw(fmt.Sprintf("GET http://evil.com:%d/ HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", port, appH))
	c.check("absolute-form URI that differs from Host -> 421", err == nil && status == 421, "status %d err %v", status, err)
	c.status("upper-case artifact host is accepted", strings.ToUpper(hostA), "GET", pathA, nil, 200)

	// WR3, WR5, WR6: the app host.
	r := c.status("app page", appH, "GET", "/", nil, 200)
	for k, want := range map[string]string{
		"Content-Security-Policy":      a.appCSP,
		"X-Frame-Options":              "DENY",
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "no-store",
	} {
		c.headerIs("app page", r, k, want)
	}
	c.check("CSP has the real port", strings.Contains(a.appCSP, fmt.Sprintf("http://*.localhost:%d", port)), "%s", a.appCSP)
	if len(r.cookies) == 1 {
		ck := r.cookies[0]
		c.check("cookie name has the port", ck.Name == fmt.Sprintf("spike_%d", port), "%q", ck.Name)
		c.check("cookie HttpOnly, SameSite=Strict, Path=/", ck.HttpOnly && ck.SameSite == http.SameSiteStrictMode && ck.Path == "/", "%+v", ck)
		c.check("cookie has no Domain, Max-Age or Expires", ck.Domain == "" && ck.MaxAge == 0 && ck.Expires.IsZero(), "%+v", ck)
	} else {
		c.check("app page sets exactly one cookie", false, "%d cookies", len(r.cookies))
	}
	c.check("app page frames A and B with the R4 sandbox", bytes.Contains(r.body, []byte(`sandbox="`+sandboxFlags+`"`)) &&
		bytes.Contains(r.body, []byte(a.artifactURL(artifacts[0]))) && bytes.Contains(r.body, []byte(a.artifactURL(artifacts[1]))), "frames missing")
	r = c.status("app page with the cookie", appH, "GET", "/", map[string]string{"Cookie": a.cookieName + "=whatever"}, 200)
	c.check("no Set-Cookie when the cookie is present", len(r.cookies) == 0, "%d", len(r.cookies))
	for _, p := range []string{"/app.js", "/app.css", "/s14", "/s14.js", "/results"} {
		c.status("app asset "+p, appH, "GET", p, nil, 200)
	}
	c.status("OPTIONS / -> 405 (no CORS)", appH, "OPTIONS", "/", nil, 405)
	c.status("OPTIONS /rpc-test -> 405", appH, "OPTIONS", "/rpc-test?p=selfcheck-preflight", nil, 405)
	c.status("unknown app path -> 404", appH, "GET", "/nothing", nil, 404)
	c.status("PUT / -> 405", appH, "PUT", "/", nil, 405)
	c.status("Service-Worker: script on the app host -> 403", appH, "GET", "/app.js", map[string]string{"Service-Worker": "script"}, 403)

	// S3's server side: a cross-site POST arrives with Origin and without the cookie.
	c.status("POST /rpc-test", appH, "POST", "/rpc-test?p=selfcheck-s3", map[string]string{
		"Origin": "http://" + hostA, "Sec-Fetch-Site": "cross-site", "Content-Type": "text/plain",
	}, 200)

	// WR7, WR8: the artifact host.
	r = c.status("artifact A index", hostA, "GET", pathA, nil, 200)
	c.headerIs("artifact A index", r, "Content-Security-Policy", a.artCSP)
	c.headerIs("artifact A index", r, "X-Content-Type-Options", "nosniff")
	c.check("artifact A index sets no cookie", len(r.cookies) == 0 && r.header.Get("Set-Cookie") == "", "%v", r.header["Set-Cookie"])
	c.check("artifact A index names B as the other", bytes.Contains(r.body, []byte(`data-other-base="`+a.artifactURL(artifacts[1])+`"`)), "other base missing")
	c.status("artifact B index on B's host", hostB, "GET", "/a/bravo/", nil, 200)
	c.status("A's id on B's host -> 404 (R1)", hostB, "GET", pathA, nil, 404)
	c.status("B's id on A's host -> 404 (R1)", hostA, "GET", "/a/bravo/", nil, 404)
	c.status("HEAD on the artifact host", hostA, "HEAD", pathA, nil, 200)
	c.status("POST on the artifact host -> 405", hostA, "POST", pathA, nil, 405)
	c.status("OPTIONS on the artifact host -> 405", hostA, "OPTIONS", pathA, nil, 405)
	for _, p := range []string{"/", "/rpc", "/rpc-test", "/rpc/Sessions/List", "/events", "/auth", "/results", "/upload", "/open/artifact/alpha", "/app.js", "/a/alpha", "/a/alpha/../bravo/", "/a/alpha/%2e%2e/bravo/", "/a/alpha/nothing"} {
		c.status("artifact host has no "+p+" -> 404", hostA, "GET", p, nil, 404)
	}
	for _, f := range []string{"probe.js", "script.js", "style.css", "sw.js"} {
		r = c.status("artifact file "+f, hostA, "GET", pathA+f, nil, 200)
		c.headerIs("artifact file "+f, r, "Cross-Origin-Resource-Policy", "same-origin")
		c.headerIs("artifact file "+f, r, "Content-Security-Policy", a.artCSP)
	}
	r = c.status("script.js of A", hostA, "GET", pathA+"script.js", nil, 200)
	c.check("script.js sets A's global", bytes.Contains(r.body, []byte(`__spike_`+artifacts[0].Label)), "%s", r.body)
	r = c.status("style.css of B", hostB, "GET", "/a/bravo/style.css", nil, 200)
	c.check("style.css of B colours #s5box rgb(22, 0, 0)", bytes.Contains(r.body, []byte("rgb(22, 0, 0)")), "%s", r.body)
	r = c.status("pic.png", hostA, "GET", pathA+"pic.png", nil, 200)
	c.headerIs("pic.png", r, "Cross-Origin-Resource-Policy", "")
	c.headerIs("pic.png", r, "Content-Type", "image/png")
	if _, err := png.Decode(bytes.NewReader(r.body)); err != nil {
		c.check("pic.png decodes", false, "%v", err)
	} else {
		c.check("pic.png decodes", true, "")
	}
	c.status("Service-Worker: script on the artifact host -> 403", hostA, "GET", pathA+"sw.js", map[string]string{"Service-Worker": "script"}, 403)

	// Reports: /report/<probe>/<result> on the probe's own host.
	c.status("report on A's host", hostA, "GET", "/report/selfcheck-report/hello%2Fworld", map[string]string{
		"Cookie": a.cookieName + "=SECRETVALUE; other=1", "Origin": "http://" + hostA, "Sec-Fetch-Site": "same-origin",
	}, 204)
	c.status("report with a bad probe name -> 400", hostA, "GET", "/report/bad%20name/x", nil, 400)
	c.status("POST to /report -> 405", hostA, "POST", "/report/x/y", nil, 405)
	res := a.results.snapshot()
	var got *record
	for i := range res {
		if res[i].Probe == "selfcheck-report" {
			got = &res[i]
		}
	}
	if got == nil {
		c.check("the report is recorded", false, "not found among %d results", len(res))
	} else {
		c.check("the report is recorded with host, browser, result, origin, sfs, cookie names",
			got.Host == hostA && got.Browser == "go" && got.Result == "hello/world" && got.Origin == "http://"+hostA &&
				got.SecFetchSite == "same-origin" && got.CookieSeen && strings.Join(got.CookieNames, ",") == "other,"+a.cookieName,
			"%+v", *got)
	}
	r = c.status("/results", appH, "GET", "/results", nil, 200)
	var rows []record
	c.check("/results is JSON with the report", json.Unmarshal(r.body, &rows) == nil && len(rows) >= 2, "%d rows", len(rows))
	r = c.status("/seen", appH, "GET", "/seen?probe=selfcheck-report&since=0", nil, 200)
	c.check("/seen finds a recorded probe", strings.TrimSpace(string(r.body)) == `{"seen":true}`, "%s", r.body)
	r = c.status("/seen (future)", appH, "GET", fmt.Sprintf("/seen?probe=selfcheck-report&since=%d", time.Now().Add(time.Hour).UnixMilli()), nil, 200)
	c.check("/seen ignores older records", strings.TrimSpace(string(r.body)) == `{"seen":false}`, "%s", r.body)

	// The app cookie is not recorded by value anywhere.
	for _, f := range []string{"results.jsonl", "requests.jsonl"} {
		b, err := os.ReadFile(c.run.dir + "/" + f)
		c.check(f+" never holds a cookie value", err == nil && !bytes.Contains(b, []byte("SECRETVALUE")) && !bytes.Contains(b, []byte(a.cookieVal)), "err %v", err)
	}

	// SSE: the stream opens, says hello and is counted until it closes.
	c.checkEvents(appH)

	c.check("no response carries Access-Control-* (WR5)", len(c.cors) == 0, "%v", c.cors)
	c.check("no event stream is left open", c.run.app.sse.Load() == 0, "%d open", c.run.app.sse.Load())
}

func (c *checker) checkEvents(appH string) {
	req, _ := http.NewRequest("GET", "http://"+c.addr+"/events?p=selfcheck-sse", nil)
	req.Host = appH
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := (&http.Client{Transport: c.client.Transport}).Do(req.WithContext(ctx))
	if err != nil {
		c.check("GET /events", false, "%v", err)
		return
	}
	defer resp.Body.Close()
	c.check("GET /events is an event stream", resp.StatusCode == 200 && strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream"), "%d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	line := make(chan string, 1)
	go func() {
		br := bufio.NewReader(resp.Body)
		for {
			s, err := br.ReadString('\n')
			if err != nil {
				line <- ""
				return
			}
			if strings.HasPrefix(s, "event: hello") {
				line <- s
				return
			}
		}
	}()
	select {
	case s := <-line:
		c.check("event stream says hello", s != "", "stream ended")
	case <-time.After(3 * time.Second):
		c.check("event stream says hello", false, "timeout")
	}
	c.check("the stream is counted while open", c.run.app.sse.Load() == 1, "%d", c.run.app.sse.Load())
	cancel()
	for i := 0; i < 50 && c.run.app.sse.Load() != 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
}

// runSelfcheck is `-selfcheck`: start the server on a free port, check it, stop it.
func runSelfcheck(dir string, out io.Writer) error {
	run, err := start(0, false, dir)
	if err != nil {
		return err
	}
	c := newChecker(run, out)
	c.runAll()
	run.stop()

	// Informative only: what Go's resolver says about the artifact host name.
	for _, art := range artifacts {
		name := art.Label + ".localhost"
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		addrs, err := net.DefaultResolver.LookupHost(ctx, name)
		cancel()
		fmt.Fprintf(out, "INFO  Go resolver for %s: %v (err: %v)\n", name, addrs, err)
	}
	fmt.Fprintf(out, "selfcheck: %d passed, %d failed\n", c.passed, c.failed)
	if c.failed > 0 {
		return errors.New("selfcheck failed")
	}
	return nil
}
