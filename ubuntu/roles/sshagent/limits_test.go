package sshagent

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// listRequest is a whole request for the agent's keys, as ssh sends it: its length, then its type.
var listRequest = []byte{0, 0, 0, 1, 11}

// serveWithin serves a fresh key's agent under lim, and returns its socket.
func serveWithin(t *testing.T, lim limits) string {
	key, _ := newKey(t)
	a, err := New(key, "ci")
	if err != nil {
		t.Fatal(err)
	}
	return listening(t, func(ctx context.Context, l net.Listener, log func(string)) error {
		return serve(ctx, l, a, log, lim)
	})
}

// answer reads one answer's type within wait, or the error that ended the read.
func answer(conn net.Conn, wait time.Duration) (byte, error) {
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		return 0, err
	}
	var n [4]byte
	if _, err := io.ReadFull(conn, n[:]); err != nil {
		return 0, err
	}
	body := make([]byte, binary.BigEndian.Uint32(n[:]))
	if _, err := io.ReadFull(conn, body); err != nil {
		return 0, err
	}
	return body[0], nil
}

// send writes b to conn, and fails the test where it cannot.
func send(t *testing.T, conn net.Conn, b []byte) {
	if _, err := conn.Write(b); err != nil {
		t.Fatal(err)
	}
}

func TestTheAgentEndsARequestOverOpenSSHsCap(t *testing.T) {
	t.Parallel()
	// x/crypto takes 16 MiB, and allocates it before the body comes: a guest would hold that much
	// of the host's memory for each connection it keeps.
	key, _ := newKey(t)
	a, err := New(key, "ci")
	if err != nil {
		t.Fatal(err)
	}
	sock := listening(t, func(ctx context.Context, l net.Listener, log func(string)) error {
		return Serve(ctx, l, a, log)
	})
	for _, n := range []uint32{16 << 20, 256<<10 + 1} {
		conn := dial(t, sock)
		send(t, conn, binary.BigEndian.AppendUint32(nil, n))
		if _, err := answer(conn, 5*time.Second); !errors.Is(err, io.EOF) {
			t.Errorf("a request of %d bytes: %v, want the connection ended", n, err)
		}
	}
}

func TestTheAgentEndsARequestWhoseBodyStalls(t *testing.T) {
	t.Parallel()
	conn := dial(t, serveWithin(t, limits{conns: 2, request: 64, time: 100 * time.Millisecond}))
	send(t, conn, []byte{0, 0, 0, 10, 11, 0, 0})
	if _, err := answer(conn, 5*time.Second); !errors.Is(err, io.EOF) {
		t.Errorf("a request whose body stalls: %v, want the connection ended", err)
	}
}

func TestTheAgentLetsAConnectionIdle(t *testing.T) {
	t.Parallel()
	// ssh and git keep their connection, and may wait long between two requests.
	conn := dial(t, serveWithin(t, limits{conns: 2, request: 64, time: 100 * time.Millisecond}))
	for range 2 {
		send(t, conn, listRequest)
		if typ, err := answer(conn, 5*time.Second); err != nil || typ != 12 {
			t.Fatalf("list: type %d, %v; want the list", typ, err)
		}
		time.Sleep(300 * time.Millisecond)
	}
	// Two requests in one write are two answers, as the agent reads a request's bytes alone.
	send(t, conn, append(append([]byte{}, listRequest...), listRequest...))
	for range 2 {
		if typ, err := answer(conn, 5*time.Second); err != nil || typ != 12 {
			t.Fatalf("list sent twice at once: type %d, %v; want two lists", typ, err)
		}
	}
}

func TestTheAgentServesItsCapAndTheNextWaits(t *testing.T) {
	t.Parallel()
	sock := serveWithin(t, limits{conns: 2, request: 64, time: time.Second})
	held := []net.Conn{dial(t, sock), dial(t, sock)}
	for _, conn := range held {
		send(t, conn, listRequest)
		if _, err := answer(conn, 5*time.Second); err != nil {
			t.Fatalf("a connection within the cap: %v, want the list", err)
		}
	}
	next := dial(t, sock)
	send(t, next, listRequest)
	if _, err := answer(next, 200*time.Millisecond); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a connection past the cap: %v, want it to wait", err)
	}
	_ = held[0].Close()
	if typ, err := answer(next, 5*time.Second); err != nil || typ != 12 {
		t.Errorf("the waiting connection, once one closed: type %d, %v; want the list", typ, err)
	}
}
