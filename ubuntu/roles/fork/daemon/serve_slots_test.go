package daemon

import (
	"net"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// opened dials the socket, and reports whether the service keeps the connection open past a pause.
func opened(t *testing.T, sock string) bool {
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	time.Sleep(100 * time.Millisecond)
	_ = c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, err = c.Read(make([]byte, 1))
	return err != nil && isTimeout(err)
}

// A guest's forks share its slots, as an exec holds one for as long as its command runs. A subtree
// of many forks holds no more of the service than its guest.
func TestASubtreeSharesItsGuestsSlots(t *testing.T) {
	h := newHost(t, family(t), "a", "a-1", "b")
	h.svc.PerListener, h.svc.PerService = 2, 16
	h.run(t)
	if !opened(t, h.sock("a")) || !opened(t, h.sock("a-1")) {
		t.Fatal("a connection under the caps was closed")
	}
	if opened(t, h.sock("a-1")) || opened(t, h.sock("a")) {
		t.Error("a third connection of a's subtree, of two slots, stays open")
	}
	if !opened(t, h.sock("b")) {
		t.Error("b's connection was closed while a's subtree held its own slots")
	}
}

// Root's socket draws on none of the service's slots, so the guests' connections leave it its own.
func TestRootKeepsItsSlotsAtTheTotal(t *testing.T) {
	h := newHost(t, family(t), "a", "b")
	h.svc.PerListener, h.svc.PerService = 2, 2
	h.run(t)
	if !opened(t, h.sock("a")) || !opened(t, h.sock("b")) {
		t.Fatal("a connection under the caps was closed")
	}
	payload, err := wire.Call(wire.OpList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if frames := call(t, h.svc.RootSocket, payload); len(frames) != 1 || frames[0].Type != wire.TypeReply {
		t.Errorf("root's list at the service's total = %q", frames)
	}
}
