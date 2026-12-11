// Package server is the only place of ccweb that listens (docs/ccweb/02-security.md
// WR1) and the whole HTTP surface of the app: host routing, the token and cookie,
// the guards, the headers, the static files, the SSE hub and the RPC endpoint.
package server

import (
	"fmt"
	"net"
	"strconv"
)

// Host is the only address ccweb listens on (WR1): no other, no configuration.
const Host = "127.0.0.1"

// Listen opens the listener on 127.0.0.1:port; 0 asks for a free port.
func Listen(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("port %d is out of range", port)
	}
	return net.Listen("tcp4", net.JoinHostPort(Host, strconv.Itoa(port)))
}

// CheckLoopback reports an error unless addr is a loopback TCP address.
func CheckLoopback(addr net.Addr) error {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("listener address %v is not a TCP address", addr)
	}
	if !tcp.IP.IsLoopback() {
		return fmt.Errorf("refusing to serve on %v: not a loopback address", addr)
	}
	return nil
}

// Port returns the port of a TCP listener.
func Port(ln net.Listener) (int, error) {
	tcp, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("listener address %v is not a TCP address", ln.Addr())
	}
	return tcp.Port, nil
}
