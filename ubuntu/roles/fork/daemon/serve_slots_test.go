package daemon

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A loaded runner may close a connection over the caps late, so a close gets a long wait and an
// open a short one. Both stay under the service's first-frame wait.
const (
	stays  = 300 * time.Millisecond
	closes = 5 * time.Second
)

// opened dials the socket, and reports whether the service keeps the connection open for wait.
func opened(t *testing.T, sock string, wait time.Duration) bool {
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetReadDeadline(time.Now().Add(wait))
	_, err = c.Read(make([]byte, 1))
	return err != nil && isTimeout(err)
}

// A guest's forks share its slots, as an exec holds one for as long as its command runs. A subtree
// of many forks holds no more of the service than its guest.
func TestASubtreeSharesItsGuestsSlots(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a", "a-1", "b")
	h.svc.PerListener, h.svc.PerService = 2, 16
	began := make(chan struct{}, 2)
	h.svc.ops = append(h.svc.ops, Handle("hold", OnNone, nil, func(c *Call, _ struct{}) (any, error) {
		began <- struct{}{}
		<-c.Ctx.Done()
		return nil, c.Ctx.Err()
	}))
	h.run(t)
	// Two listeners accept apart, so a slot is held once its call runs.
	for _, name := range []string{"a", "a-1"} {
		openCall(t, h.sock(name), "hold", nil)
		select {
		case <-began:
		case <-time.After(closes):
			t.Fatalf("%s's call under the caps did not run", name)
		}
	}
	if opened(t, h.sock("a-1"), closes) || opened(t, h.sock("a"), closes) {
		t.Error("a third connection of a's subtree, of two slots, stays open")
	}
	if !opened(t, h.sock("b"), stays) {
		t.Error("b's connection was closed while a's subtree held its own slots")
	}
}

// Root's socket draws on none of the service's slots, so the guests' connections leave it its own.
func TestRootKeepsItsSlotsAtTheTotal(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a", "b")
	h.svc.PerListener, h.svc.PerService = 2, 2
	h.run(t)
	if !opened(t, h.sock("a"), stays) || !opened(t, h.sock("b"), stays) {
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

// A connection that the service closes half a second late reads as closed.
func TestOpenedWaitsForALateClose(t *testing.T) {
	t.Parallel()
	sock := filepath.Join(t.TempDir(), "late.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err == nil {
			time.Sleep(500 * time.Millisecond)
			_ = c.Close()
		}
	}()
	if opened(t, sock, closes) {
		t.Error("a connection closed half a second late reads as open")
	}
}
