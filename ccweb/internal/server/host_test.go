package server

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// WR2: the Host header decides before anything else runs.
func TestHostClassification(t *testing.T) {
	const hex = "0123456789abcdef"
	for _, c := range []struct {
		host string
		want hostKind
	}{
		{"127.0.0.1:8123", hostApp},
		{"127.0.0.1:8124", hostUnknown},
		{"127.0.0.1:08123", hostUnknown},
		{"127.0.0.1", hostUnknown},
		{"127.0.0.1.:8123", hostUnknown},
		{"[127.0.0.1]:8123", hostUnknown},
		{" 127.0.0.1:8123", hostUnknown},
		{"localhost:8123", hostUnknown},
		{"[::1]:8123", hostUnknown},
		{"evil.com:8123", hostUnknown},
		{"127.0.0.1.evil.com:8123", hostUnknown},
		{"evil.com:8123@127.0.0.1:8123", hostUnknown},
		{"h" + hex + ".localhost:8123", hostArtifact},
		{"H" + hex + ".LOCALHOST:8123", hostArtifact}, // lower-cased
		{"h" + hex + ".localhost.:8123", hostUnknown},
		{"h" + hex[:15] + ".localhost:8123", hostUnknown},
		{"h" + hex + "0.localhost:8123", hostUnknown},
		{"h" + hex + ".localhost", hostUnknown},
		{"h" + hex + ".localhost:8124", hostUnknown},
		{"h" + hex[:15] + "g.localhost:8123", hostUnknown},
		{"x.h" + hex + ".localhost:8123", hostUnknown},
		{"h" + hex + ".localhost.evil.com:8123", hostUnknown},
		{"", hostUnknown},
	} {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		r.Host = c.host
		if got := classifyHost(r, port); got != c.want {
			t.Errorf("Host %q: %d, want %d", c.host, got, c.want)
		}
	}
}

// A real server overwrites r.Host with the host of an absolute-form target, so
// the check has to work through a real connection (WR2).
func TestAbsoluteFormOnTheWire(t *testing.T) {
	l := startLive(t)
	addr := "127.0.0.1:" + strconv.Itoa(l.port)
	for _, c := range []struct {
		line, host string
		want       string
	}{
		{"GET http://" + addr + "/ HTTP/1.1", "evil.com:" + strconv.Itoa(l.port), "421"},
		{"GET http://evil.com:" + strconv.Itoa(l.port) + "/ HTTP/1.1", addr, "421"},
		{"GET http://" + addr + "/ HTTP/1.1", addr, "421"},
		{"GET / HTTP/1.1", addr, "401"}, // reaches the app: no cookie
	} {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintf(conn, "%s\r\nHost: %s\r\nConnection: close\r\n\r\n", c.line, c.host)
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatalf("%q Host %q: %v", c.line, c.host, err)
		}
		resp.Body.Close()
		conn.Close()
		if got := strconv.Itoa(resp.StatusCode); got != c.want {
			t.Errorf("%q Host %q: %s, want %s", c.line, c.host, got, c.want)
		}
	}
}

// Every endpoint answers 421 with an empty body for a foreign Host, and no
// handler runs.
func TestForeignHostsReachNothing(t *testing.T) {
	g := newRig(t)
	hosts := []string{"127.0.0.1:8124", "localhost:8123", "evil.com:8123", "127.0.0.1", "h0123456789abcdef.localhost.:8123", "h0123456789abcde.localhost:8123", noHost}
	targets := []struct{ method, target string }{
		{"GET", "/"}, {"GET", "/main.js"}, {"GET", "/auth?t=" + g.secrets.token}, {"GET", "/events"},
		{"GET", "/open/artifact/x"}, {"POST", "/rpc/Probe/Count"}, {"POST", "/upload"}, {"OPTIONS", "/rpc/Probe/Count"},
		{"GET", "/a/x/"}, {"PUT", "/"},
	}
	for _, host := range hosts {
		for _, tg := range targets {
			w := g.do(req{
				method: tg.method, host: host, target: tg.target, signIn: true, body: "[]",
				header: map[string]string{"Origin": "http://" + appHost, "Content-Type": "application/json"},
			})
			if w.Code != http.StatusMisdirectedRequest || bodyOf(w) != "" {
				t.Errorf("Host %q %s %s: %d %q", host, tg.method, tg.target, w.Code, bodyOf(w))
			}
			if w.Header().Get("Set-Cookie") != "" {
				t.Errorf("Host %q %s %s: a cookie was set", host, tg.method, tg.target)
			}
		}
	}
	if g.probe.calls.Load() != 0 {
		t.Error("a handler ran for a foreign host")
	}
}
