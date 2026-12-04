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

// A device runs its proxy as the guest's id, and a socket in the guest has its owner and mode.
func TestProxyOfEachHandleIsTheGuests(t *testing.T) {
	got := SSHAgent.Proxy("/run/ws/guests/lab", 900001)
	want := map[string]any{
		"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/ssh-agent.sock",
		"connect": "unix:/run/ws/guests/lab/ssh-agent.sock", "security.uid": "900001", "security.gid": "900001",
		"uid": "0", "gid": "0", "mode": "0600",
	}
	if len(got) != len(want) {
		t.Errorf("Proxy = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("Proxy[%s] = %v, want %v", k, got[k], v)
		}
	}
	port := GitProxyGit.Proxy("/run/ws/guests/lab", 900001)
	if _, ok := port["mode"]; ok || port["listen"] != "tcp:127.0.0.1:14380" {
		t.Errorf("a port's device holds no mode and listens on its port: %v", port)
	}
}
