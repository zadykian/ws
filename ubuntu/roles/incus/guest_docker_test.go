package incus

import (
	"maps"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// dockerJSON is lab's device of its Docker volume as Incus lists it.
const dockerJSON = `"docker":{"type":"disk","pool":"ws","source":"lab-docker","path":"/var/lib/docker"}`

func TestGuestMountsItsDockerVolume(t *testing.T) {
	devices := launchedDevices(t, lab, 900001)
	want := map[string]string{"type": "disk", "pool": "ws", "source": "lab-docker", "path": "/var/lib/docker"}
	if got := devices["docker"]; !maps.Equal(got, want) {
		t.Errorf("devices.docker = %v, want %v, with no dependent key: a snapshot of the guest leaves the volume out", got, want)
	}
}

func TestAHeldGuestWithoutItsDockerDeviceIsEdited(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, `,`+dockerJSON, "", 1))}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.docker" {
		t.Errorf("first line = %q", head)
	}
}
