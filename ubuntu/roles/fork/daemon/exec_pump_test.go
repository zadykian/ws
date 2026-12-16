package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A command that reads none of its input still takes the client's new size, and ends once its
// client closes. So a client gone leaves no command running on.
func TestExecReadsTheClientWhileTheCommandReadsNoInput(t *testing.T) {
	t.Parallel()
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
