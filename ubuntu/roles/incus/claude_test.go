package incus

import (
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// claudeJSON is lab's device of its claude volume as Incus lists it.
const claudeJSON = `"claude":{"type":"disk","pool":"ws","source":"lab-claude","path":"/var/lib/ws/claude"}`

func TestClaudeVolumeIsShiftedWithNoSchedule(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage volume create ws lab-claude"] = effecttest.Result{}
	changes, err := ClaudeVolume(m, lab).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "create the storage volume lab-claude" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := "config:\n    security.shifted: \"true\"\ndescription: ws's claude files of lab\n"; m.Inputs[0] != want {
		t.Errorf("the volume's YAML = %q, want %q: shifted, with no size and no schedule", m.Inputs[0], want)
	}
}

func TestClaudeVolumeIsMadeBeforeItsGuest(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, []values.Guest{resolvedWith(t, lab, "WS_TUNNEL_ADDRESS: 10.99.3.1/24\n")}, release, &effecttest.Out{})
	if err != nil || len(steps) <= firstInstance {
		t.Fatalf("steps = %d, err = %v", len(steps), err)
	}
	vol, ok := steps[firstInstance-1].(object.Object)
	if !ok || vol.Name != "lab-claude" {
		t.Errorf("the step before the guest is %#v, want the volume lab-claude", steps[firstInstance-1])
	}
}

func TestGuestMountsItsClaudeVolume(t *testing.T) {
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
	want := map[string]string{"type": "disk", "pool": "ws", "source": "lab-claude", "path": "/var/lib/ws/claude"}
	if got := guest.Devices["claude"]; !maps.Equal(got, want) {
		t.Errorf("devices.claude = %v, want %v, with no dependent key: a snapshot or a delete leaves the volume out", got, want)
	}
}

func TestAHeldGuestWithoutItsClaudeDeviceIsEdited(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, `,`+claudeJSON, "", 1))}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.claude" {
		t.Errorf("first line = %q", head)
	}
}
