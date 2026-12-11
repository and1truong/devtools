package server

import (
	"net"
	"strings"
	"testing"
)

func TestListenIsLoopbackOnly(t *testing.T) {
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	tcp := ln.Addr().(*net.TCPAddr)
	if !tcp.IP.Equal(net.IPv4(127, 0, 0, 1)) || tcp.Port == 0 {
		t.Errorf("listening on %v", tcp)
	}
	if err := CheckLoopback(ln.Addr()); err != nil {
		t.Error(err)
	}
	if p, err := Port(ln); err != nil || p != tcp.Port {
		t.Errorf("Port = %d, %v", p, err)
	}
	for _, port := range []int{-1, 65536} {
		if _, err := Listen(port); err == nil {
			t.Errorf("port %d accepted", port)
		}
	}
}

// WR1: the check that stands between a wrong listener and a served request.
func TestCheckLoopbackRefusesTheRest(t *testing.T) {
	for _, addr := range []net.Addr{
		&net.TCPAddr{IP: net.IPv4zero, Port: 80},
		&net.TCPAddr{IP: net.IPv6unspecified, Port: 80},
		&net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: 80},
		&net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 80},
		&net.TCPAddr{Port: 80},
		&net.UnixAddr{Name: "/tmp/x", Net: "unix"},
	} {
		if err := CheckLoopback(addr); err == nil {
			t.Errorf("%v accepted", addr)
		}
	}
	for _, addr := range []net.Addr{
		&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80},
		&net.TCPAddr{IP: net.IPv6loopback, Port: 80},
	} {
		if err := CheckLoopback(addr); err != nil {
			t.Errorf("%v refused: %v", addr, err)
		}
	}
}

type fakeListener struct {
	addr   net.Addr
	closed bool
}

func (f *fakeListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (f *fakeListener) Close() error              { f.closed = true; return nil }
func (f *fakeListener) Addr() net.Addr            { return f.addr }

func TestServeRefusesAForeignListener(t *testing.T) {
	g := newRig(t)
	for _, c := range []struct {
		addr net.Addr
		why  string
	}{
		{&net.TCPAddr{IP: net.IPv4zero, Port: port}, "loopback"},
		{&net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: port}, "loopback"},
		{&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port + 1}, "port"},
	} {
		ln := &fakeListener{addr: c.addr}
		err := g.s.Serve(ln)
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%v: err = %v", c.addr, err)
		}
		if !ln.closed {
			t.Errorf("%v: the listener was left open", c.addr)
		}
	}
}
