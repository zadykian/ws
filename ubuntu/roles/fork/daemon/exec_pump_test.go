package daemon

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A command that reads none of its input still takes the client's new size, and ends once its
// client closes. So a client gone leaves no command running on.
func TestExecReadsTheClientWhileTheCommandReadsNoInput(t *testing.T) {
	sized, ended := make(chan [2]uint16, 1), make(chan struct{})
	h, s := execHost(t, 8, func(ctx context.Context, _ []string, spec effect.StreamSpec) (int, error) {
		defer close(ended)
		select {
		case size := <-spec.TTY.Resize:
			sized <- size
		case <-ctx.Done():
		}
		<-ctx.Done()
		return -1, ctx.Err()
	})
	conn := startExec(t, h, wire.ExecRequest{Name: "a-1", TTY: true, Rows: 24, Cols: 80})
	<-s.execs
	for _, f := range []wire.Frame{{Type: wire.TypeIn, Payload: make([]byte, wire.MaxData)},
		{Type: wire.TypeIn, Payload: []byte("x")}, {Type: wire.TypeSize, Payload: wire.SizePayload(50, 132)}} {
		if err := wire.WriteFrame(conn, f.Type, f.Payload); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case size := <-sized:
		if size != [2]uint16{50, 132} {
			t.Errorf("size %v, want 50 132", size)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the size waited on the command's read of its input")
	}
	_ = conn.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the command ran on after its client closed")
	}
}

// startExec dials a's socket and sends an exec of the request, whose connection the test closes.
func startExec(t *testing.T, h *host, req wire.ExecRequest) net.Conn {
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	payload, _ := wire.Call(wire.OpExec, req)
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	return conn
}
