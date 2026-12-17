package incus

import (
	"maps"
	"testing"
)

// forkJSON is lab's fork device as Incus lists it, whose values are all text.
const forkJSON = `"fork":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/fork.sock",` +
	`"connect":"unix:/run/ws/guests/lab/fork.sock","uid":"0","gid":"0","mode":"0600","security.uid":"900001","security.gid":"900001"}`

// Each guest reaches the fork service by a socket of its own directory on the host, as its own id.
// The socket in the guest is root's alone.
func TestGuestForkDeviceConnectsToItsDirectory(t *testing.T) {
	t.Parallel()
	devices := launchedDevices(t, lab, 900002)
	want := map[string]string{
		"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/fork.sock",
		"connect": "unix:/run/ws/guests/lab/fork.sock", "uid": "0", "gid": "0", "mode": "0600",
		"security.uid": "900002", "security.gid": "900002",
	}
	if got := devices["fork"]; !maps.Equal(got, want) {
		t.Errorf("devices.fork = %v, want %v", got, want)
	}
}
