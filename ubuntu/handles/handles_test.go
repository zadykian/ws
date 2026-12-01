package handles

import (
	"strings"
	"testing"
)

// A guest's devices are five, each with its own name and its own guest end.
func TestEachHandleHasItsOwnDeviceAndGuestEnd(t *testing.T) {
	devices, ends := map[string]bool{}, map[string]bool{}
	for _, h := range All() {
		if devices[h.Device] || ends[h.Listen()] {
			t.Errorf("%s repeats a device or a guest end: %s", h.Device, h.Listen())
		}
		devices[h.Device], ends[h.Listen()] = true, true
		if (h.Socket == "") == (h.Port == "") || (h.HostFile == "") == (h.HostAddr == "") {
			t.Errorf("%s has not one guest end and one host end: %+v", h.Device, h)
		}
	}
	if len(devices) != 5 {
		t.Errorf("%d handles, want 5", len(devices))
	}
}

// The host's end is a file in the guest's directory, or the host's loopback.
func TestTheHostEndIsAFileOrALoopbackAddress(t *testing.T) {
	if got := SSHAgent.Connect("/run/ws/guests/lab"); got != "unix:/run/ws/guests/lab/ssh-agent.sock" {
		t.Errorf("connect %s", got)
	}
	if got := OTLP.Connect("/run/ws/guests/lab"); got != "tcp:127.0.0.1:4319" {
		t.Errorf("connect %s", got)
	}
	if !strings.HasPrefix(GitProxyGit.Listen(), "tcp:127.0.0.1:") {
		t.Errorf("git listens at %s", GitProxyGit.Listen())
	}
}

// Every socket holds a mode, and the collector's is otelcol-contrib's.
func TestEverySocketHoldsItsOwnerAndMode(t *testing.T) {
	for _, h := range All() {
		if h.Socket != "" && h.Mode != "0600" {
			t.Errorf("%s socket mode %q, want 0600", h.Device, h.Mode)
		}
	}
	if OTLP.Owner != 800 || SSHAgent.Owner != 0 {
		t.Errorf("owners %d and %d, want 800 and 0", OTLP.Owner, SSHAgent.Owner)
	}
}
