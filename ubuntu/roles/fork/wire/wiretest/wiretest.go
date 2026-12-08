// Package wiretest is the fake fork service that the tests of the client and of the fork commands
// share. Its handler answers each call at a unix socket.
package wiretest

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Serve listens at a socket in a short directory, as a unix socket's path is short, and returns its
// path. Each connection gets a goroutine that reads its request frame and calls handle with the
// request, then closes the connection. A frame that does not read as a request gets no handle.
func Serve(t *testing.T, handle func(net.Conn, wire.Request)) string {
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "fork.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveOne(conn, handle)
		}
	}()
	return path
}

func serveOne(conn net.Conn, handle func(net.Conn, wire.Request)) {
	defer func() { _ = conn.Close() }()
	frame, err := wire.ReadFrame(conn, wire.MaxRequest)
	if err != nil {
		return
	}
	var req wire.Request
	if wire.Decode(frame.Payload, &req) == nil {
		handle(conn, req)
	}
}
