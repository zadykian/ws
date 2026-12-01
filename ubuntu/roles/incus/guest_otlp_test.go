package incus

import (
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// otlpJSON is lab's proxy device as Incus lists it, whose values are all text.
const otlpJSON = `"otlp":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/otlp.sock","connect":"tcp:127.0.0.1:4319",` +
	`"uid":"800","gid":"800","mode":"0600","security.uid":"900001","security.gid":"900001"}`

// The guest's collector reaches the host's collector by a socket that only otelcol-contrib opens.
// Its proxy runs as the guest's id, never as the host's root.
func TestAGuestsProxyToSigNozRunsAsItsID(t *testing.T) {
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
		"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/otlp.sock", "connect": "tcp:" + handles.GuestsIntake,
		"uid": "800", "gid": "800", "mode": "0600", "security.uid": "900002", "security.gid": "900002",
	}
	if got := guest.Devices["otlp"]; !maps.Equal(got, want) {
		t.Errorf("devices.otlp = %v, want %v", got, want)
	}
}

// A proxy that lost its drop of privilege would run as the host's root. One that lost its mode
// would open the socket to every process of the guest. Either is edited back.
func TestAProxyThatLostItsPrivilegeDropOrItsModeIsEdited(t *testing.T) {
	lost := `"otlp":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/otlp.sock","connect":"tcp:127.0.0.1:4319","uid":"800","gid":"800","mode":"0644"}`
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, otlpJSON, lost, 1))}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	head, _, _ := strings.Cut(changes[0].String(), "\n")
	if want := "edit the guest lab: devices.otlp.mode, devices.otlp.security.gid, devices.otlp.security.uid"; head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}

// A device that still connects to SigNoz's intake, past the host's collector, is edited to the
// collector's receiver of the guests.
func TestADeviceToSigNozsIntakeIsEditedToTheCollector(t *testing.T) {
	past := strings.Replace(otlpJSON, handles.GuestsIntake, values.SignozIntake, 1)
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, otlpJSON, past, 1))}
	changes, err := Guest(m, slotted(t, lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	head, _, _ := strings.Cut(changes[0].String(), "\n")
	if want := "edit the guest lab: devices.otlp.connect"; head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}
