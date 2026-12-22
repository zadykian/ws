package incus

import (
	"maps"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// dockerJSON, claudeJSON and historyJSON are lab's devices of its three volumes as Incus lists
// them.
const (
	dockerJSON  = `"docker":{"type":"disk","pool":"ws","source":"lab-docker","path":"/var/lib/docker"}`
	claudeJSON  = `"claude":{"type":"disk","pool":"ws","source":"lab-claude","path":"/var/lib/ws/claude"}`
	historyJSON = `"history":{"type":"disk","pool":"ws","source":"lab-history","path":"/var/lib/ws/history"}`
)

// guestVolumes are lab's three custom volumes in the list's order, each with no snapshot schedule.
// Docker's data has a size, and the two that the forks share are shifted, with no size.
var guestVolumes = []struct {
	name   string
	yaml   string
	device string
	path   string
	held   string
}{
	{"lab-docker", "config:\n    size: 100GiB\ndescription: ws's Docker data of lab\n", "docker", "/var/lib/docker", dockerJSON},
	{"lab-claude", "config:\n    security.shifted: \"true\"\ndescription: ws's claude files of lab\n", "claude", "/var/lib/ws/claude", claudeJSON},
	{"lab-history", "config:\n    security.shifted: \"true\"\ndescription: ws's shell history of lab\n", "history", "/var/lib/ws/history", historyJSON},
}

// labVolume is lab's i-th volume of guestVolumes, as the list gives it for g.
func labVolume(t *testing.T, m effect.Machine, g values.Guest, i int) object.Object {
	t.Helper()
	list := GuestVolumes()
	if len(list) != len(guestVolumes) {
		t.Fatalf("a guest has %d volumes, want %d", len(list), len(guestVolumes))
	}
	return list[i].Object(m, g)
}

func TestAGuestsVolumeIsCreatedWithItsConfigAndNoSchedule(t *testing.T) {
	t.Parallel()
	for i, v := range guestVolumes {
		m := effecttest.NewMachine()
		m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
		m.Results["incus storage volume create ws "+v.name] = effecttest.Result{}
		changes, err := labVolume(t, m, lab, i).Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("%s: changes = %v, err = %v", v.name, changes, err)
		}
		if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "create the storage volume "+v.name {
			t.Errorf("%s: first line = %q", v.name, head)
		}
		if err := changes[0].Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		if m.Inputs[0] != v.yaml {
			t.Errorf("the YAML of %s = %q, want %q", v.name, m.Inputs[0], v.yaml)
		}
	}
}

func TestGuestMountsItsVolumes(t *testing.T) {
	t.Parallel()
	devices := launchedDevices(t, lab, 900001)
	for _, v := range guestVolumes {
		want := map[string]string{"type": "disk", "pool": "ws", "source": v.name, "path": v.path}
		if got := devices[v.device]; !maps.Equal(got, want) {
			t.Errorf("devices.%s = %v, want %v, with no dependent key: a snapshot or a delete of the guest leaves the volume out",
				v.device, got, want)
		}
	}
}

func TestAHeldGuestWithoutAVolumesDeviceIsEdited(t *testing.T) {
	t.Parallel()
	for _, v := range guestVolumes {
		m := effecttest.NewMachine()
		m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, `,`+v.held, "", 1))}
		changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("%s: changes = %v, err = %v", v.device, changes, err)
		}
		if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices."+v.device {
			t.Errorf("first line = %q", head)
		}
	}
}

func TestVolumesAreMadeBeforeTheirGuest(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, []values.Guest{resolvedWith(t, lab, "")}, release, &effecttest.Out{})
	if err != nil {
		t.Fatal(err)
	}
	parts := chainOf(t, steps, 0)
	for i, want := range []string{"lab-docker", "lab-claude", "lab-history", "lab"} {
		if step, ok := parts[i].(object.Object); !ok || step.Name != want {
			t.Errorf("step %d of the chain is %#v, want %s", i, parts[i], want)
		}
	}
}
