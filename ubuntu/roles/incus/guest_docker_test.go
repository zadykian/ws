package incus

import (
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// dockerJSON is lab's device of its Docker volume as Incus lists it.
const dockerJSON = `"docker":{"type":"disk","pool":"ws","source":"lab-docker","path":"/var/lib/docker"}`

func TestGuestMountsItsDockerVolume(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var guest struct {
		Devices map[string]map[string]string `yaml:"devices"`
	}
	if err := yaml.Unmarshal([]byte(m.Inputs[0]), &guest); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"type": "disk", "pool": "ws", "source": "lab-docker", "path": "/var/lib/docker"}
	if got := guest.Devices["docker"]; !maps.Equal(got, want) {
		t.Errorf("devices.docker = %v, want %v, with no dependent key: a snapshot of the guest leaves the volume out", got, want)
	}
}

func TestAHeldGuestWithoutItsDockerDeviceIsEdited(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, `,`+dockerJSON, "", 1))}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.docker" {
		t.Errorf("first line = %q", head)
	}
}
