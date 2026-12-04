package daemon

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNotifyReadySendsReadyToTheSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "notify")
	conn, err := net.ListenPacket("unixgram", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := NotifyReady(path); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64)
	n, _, err := conn.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "READY=1" {
		t.Errorf("read %q, %v, want READY=1", buf[:n], err)
	}
	if err := NotifyReady(""); err != nil {
		t.Errorf("no socket: %v, want nothing sent and no error", err)
	}
}
