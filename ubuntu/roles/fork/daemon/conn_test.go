package daemon

import (
	"net"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A client that closes its connection ends its call, as a killed fork run ends its create, whose
// undo then removes what it made.
func TestACallEndsWhereItsClientCloses(t *testing.T) {
	h := newHost(t, family(t), "a")
	ended := make(chan error, 1)
	h.svc.ops = append(h.svc.ops, Handle("hold", OnNone, nil, func(c *Call, _ struct{}) (any, error) {
		select {
		case <-c.Ctx.Done():
			ended <- c.Ctx.Err()
		case <-time.After(5 * time.Second):
			ended <- nil
		}
		return nil, c.Ctx.Err()
	}))
	h.run(t)
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(conn, wire.TypeRequest, []byte(`{"op":"hold"}`)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()
	if err := <-ended; err == nil {
		t.Error("the call ran on after its client closed")
	}
}
