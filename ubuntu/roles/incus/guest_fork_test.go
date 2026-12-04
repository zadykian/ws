package incus

import (
	"maps"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// forkJSON is lab's fork device as Incus lists it, whose values are all text.
const forkJSON = `"fork":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/fork.sock",` +
	`"connect":"unix:/run/ws/guests/lab/fork.sock","uid":"0","gid":"0","mode":"0600","security.uid":"900001","security.gid":"900001"}`

// Each guest reaches the fork service by a socket of its own directory on the host, as its own id.
// The socket in the guest is root's alone.
func TestGuestForkDeviceConnectsToItsDirectory(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(t, lab), 900002, false, guestAlias).Plan(t.Context())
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
		"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/fork.sock",
		"connect": "unix:/run/ws/guests/lab/fork.sock", "uid": "0", "gid": "0", "mode": "0600",
		"security.uid": "900002", "security.gid": "900002",
	}
	if got := guest.Devices["fork"]; !maps.Equal(got, want) {
		t.Errorf("devices.fork = %v, want %v", got, want)
	}
}
