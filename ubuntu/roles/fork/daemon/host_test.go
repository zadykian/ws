package daemon

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// limitsOf loads fixed limits.
func limitsOf(l Limits) func(context.Context) (Limits, error) {
	return func(context.Context) (Limits, error) { return l, nil }
}

// quiet is a machine whose stream of Incus's events brings no line until ctx ends, so that a test may
// change its machine while the service runs.
type quiet struct{ *effecttest.Machine }

func (quiet) PassLines(ctx context.Context, _ []byte, _ func(string) bool, _ string, _ ...string) error {
	<-ctx.Done()
	return ctx.Err()
}

// host is a service on real sockets under a short directory, with the instances of the list. Each
// name in dirs has its directory on disk and on the fake machine.
type host struct {
	svc  *Service
	m    *effecttest.Machine
	dir  string
	done chan struct{}
	stop context.CancelFunc
}

// newHost starts the service and waits until the guests of dirs listen.
func newHost(t *testing.T, list []byte, dirs ...string) *host {
	t.Helper()
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: list}
	for _, d := range dirs {
		if err := os.Mkdir(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
		m.Dirs[filepath.Join(dir, d)] = 0o710
	}
	svc := New(quiet{m}, ListenUnix, limitsOf(Limits{Running: 2, Total: 4, Depth: 3, Idle: time.Minute, Keep: time.Hour}))
	svc.Dir, svc.RootSocket = dir, filepath.Join(dir, "root.sock")
	// A part's reconcile reads the machine at the start, which the tests change as the service runs.
	svc.Parts = slices.DeleteFunc(svc.Parts, func(p Part) bool { return p.Reconcile != nil })
	// With no part to reconcile, a settle still reads Incus's list and the service's parts, which a test
	// changes as the service runs.
	svc.events.settle = time.Hour
	h := &host{svc: svc, m: m, dir: dir, done: make(chan struct{})}
	return h
}

// run starts the service, and waits for it to stop at the test's end.
func (h *host) run(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	h.stop = cancel
	go func() {
		defer close(h.done)
		if err := h.svc.Run(ctx); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { cancel(); <-h.done })
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(h.svc.RootSocket); err == nil {
			h.svc.mu.Lock()
			n := len(h.svc.attached)
			h.svc.mu.Unlock()
			if n > 0 {
				return
			}
		}
	}
	t.Fatal("the service did not listen in 5 s")
}

func (h *host) sock(name string) string { return filepath.Join(h.dir, name, "fork.sock") }

// call sends one request to the socket, then each frame of send, and returns the frames that come
// back, up to the last.
func call(t *testing.T, sock string, payload []byte, send ...wire.Frame) []wire.Frame {
	t.Helper()
	got, err := tryCall(sock, payload, send...)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// tryCall is call for a connection that the service may close at once, as one past a cap: it
// returns the error of the dial or of a write.
func tryCall(sock string, payload []byte, send ...wire.Frame) ([]wire.Frame, error) {
	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	for _, f := range append([]wire.Frame{{Type: wire.TypeRequest, Payload: payload}}, send...) {
		if err := wire.WriteFrame(conn, f.Type, f.Payload); err != nil {
			return nil, err
		}
	}
	var got []wire.Frame
	for {
		f, err := wire.ReadFrame(conn, wire.MaxReply)
		if err != nil {
			return got, nil
		}
		got = append(got, f)
		if f.Type == wire.TypeReply || f.Type == wire.TypeFail {
			return got, nil
		}
	}
}

// openCall dials sock and sends a request of op, and leaves the rest to the test, whose end closes
// the connection.
func openCall(t *testing.T, sock, op string, args any) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	payload, err := wire.Call(op, args)
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	return conn
}

// pipeCall has the service handle a's request over a net.Pipe, whose two ends the test gives, and
// returns the frames that came back. A socket's file stays open in a program that another test
// starts, until its exec. A pipe has none, so the service sees the client's close at once.
func pipeCall(svc *Service, client, server net.Conn, payload []byte) []wire.Frame {
	got := make(chan []wire.Frame, 1)
	go func() {
		var frames []wire.Frame
		err := wire.WriteFrame(client, wire.TypeRequest, payload)
		for err == nil {
			var f wire.Frame
			if f, err = wire.ReadFrame(client, wire.MaxReply); err == nil {
				frames = append(frames, f)
			}
		}
		got <- frames
	}()
	svc.handle(server, Caller{Name: "a"})
	return <-got
}

// listed calls list on the socket and returns the names it shows, in order.
func listed(t *testing.T, sock string) []string {
	t.Helper()
	payload, err := wire.Call(wire.OpList, nil)
	if err != nil {
		t.Fatal(err)
	}
	return listNames(t, call(t, sock, payload))
}

// listNames returns the names that a list's one reply shows, in order.
func listNames(t *testing.T, frames []wire.Frame) []string {
	t.Helper()
	if len(frames) != 1 || frames[0].Type != wire.TypeReply {
		t.Fatalf("list = %v, want one reply", frames)
	}
	var reply wire.Reply
	var forks wire.ListReply
	if err := wire.Decode(frames[0].Payload, &reply); err != nil || wire.Decode(reply.Data, &forks) != nil {
		t.Fatalf("the reply does not read: %s", frames[0].Payload)
	}
	var names []string
	for _, e := range forks.Forks {
		names = append(names, e.Name)
	}
	return names
}

func failOf(t *testing.T, frames []wire.Frame) wire.Fail {
	t.Helper()
	if len(frames) != 1 || frames[0].Type != wire.TypeFail {
		t.Fatalf("frames = %v, want one fail", frames)
	}
	var f wire.Fail
	if err := wire.Decode(frames[0].Payload, &f); err != nil {
		t.Fatal(err)
	}
	return f
}
