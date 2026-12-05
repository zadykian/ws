package incus

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// Each registry mirror is a device of the guest. Its port on the guest's loopback leads to the same
// port on the host's, and its proxy runs as the guest's own id.
func TestGuestHoldsADeviceAMirror(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(t, lab), 900002, false, guestAlias, handles.Mirrors(2)...).Plan(t.Context())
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
	want := map[string]string{
		"type": "proxy", "bind": "instance", "listen": "tcp:127.0.0.1:14402", "connect": "tcp:127.0.0.1:14402",
		"security.uid": "900002", "security.gid": "900002",
	}
	if got := guest.Devices["registry-mirror-2"]; !maps.Equal(got, want) {
		t.Errorf("devices.registry-mirror-2 = %v, want %v", got, want)
	}
	if _, ok := guest.Devices["registry-mirror-3"]; ok {
		t.Error("a third mirror's device stands, and the list holds two")
	}
}

// The build cache is a device of the guest as a mirror is, at port 14400 on both ends, and the
// proxy runs as the guest's own id.
func TestGuestHoldsTheCacheDevice(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(t, lab), 900002, false, guestAlias, handles.RegistryCache).Plan(t.Context())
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
	want := map[string]string{
		"type": "proxy", "bind": "instance", "listen": "tcp:127.0.0.1:14400", "connect": "tcp:127.0.0.1:14400",
		"security.uid": "900002", "security.gid": "900002",
	}
	if got := guest.Devices["registry-cache"]; !maps.Equal(got, want) {
		t.Errorf("devices.registry-cache = %v, want %v", got, want)
	}
}

// A guest that holds a device for each of three mirrors loses the third where the list holds two, and
// keeps the others as they stand. Incus keeps what an edit leaves out.
func TestAGuestLosesTheDeviceOfAMirrorThatTheListDropped(t *testing.T) {
	var held string
	for _, h := range handles.Mirrors(3) {
		b, err := json.Marshal(h.Proxy(GuestDir{Name: "lab"}.Path(), 900001))
		if err != nil {
			t.Fatal(err)
		}
		held += `,"` + h.Device + `":` + string(b)
	}
	list := strings.Replace(heldGuest, `"root":{"type":"disk"`, held[1:]+`,"root":{"type":"disk"`, 1)
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(list)}
	m.Results["incus config edit lab"] = effecttest.Result{}
	if changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias, handles.Mirrors(3)...).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Fatalf("with the three: changes = %v, err = %v, want none", changes, err)
	}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias, handles.Mirrors(2)...).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.registry-mirror-3" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Inputs[0], "registry-mirror-3") || !strings.Contains(m.Inputs[0], "registry-mirror-2:") || !strings.Contains(m.Inputs[0], "host_name: ws-lab") {
		t.Errorf("the edit's YAML keeps the third device, or loses the second or the NIC:\n%s", m.Inputs[0])
	}
}

// Every guest is pushed the file that names the mirrors, before its setup reads it. The host's
// unit makes it, so a missing file fails and names that unit.
func TestSetUpPushesTheMirrorsFile(t *testing.T) {
	m := effecttest.NewMachine()
	want := Pushed{M: m, Guest: "lab", From: values.MirrorsFile, To: values.MirrorsFile, Mode: "0644", MadeBy: "state/registry-instances"}
	pushed, setup := -1, -1
	for i, s := range SetUp(m, values.Guest{Name: "lab"}, release, false, &effecttest.Out{}) {
		switch s := s.(type) {
		case Pushed:
			if s.From == want.From {
				pushed = i
				if s != want {
					t.Errorf("push = %+v, want %+v", s, want)
				}
			}
		case Setup:
			setup = i
		}
	}
	if pushed < 0 || pushed > setup {
		t.Errorf("the file's push is at %d, the setup at %d", pushed, setup)
	}
}
