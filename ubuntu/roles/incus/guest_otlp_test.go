package incus

import (
	"maps"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// otlpJSON is lab's proxy device as Incus lists it, whose values are all text.
const otlpJSON = `"otlp":{"type":"proxy","bind":"instance","listen":"tcp:127.0.0.1:4317","connect":"tcp:127.0.0.1:4319",` +
	`"security.uid":"900001","security.gid":"900001"}`

// The guest's programs reach the host's collector by a port on the guest's loopback. Its proxy runs as the guest's id, never as the host's root.
func TestAGuestsProxyToTheCollectorRunsAsItsID(t *testing.T) {
	t.Parallel()
	devices := launchedDevices(t, lab, 900002)
	want := map[string]string{
		"type": "proxy", "bind": "instance", "listen": "tcp:127.0.0.1:4317", "connect": "tcp:" + handles.GuestsIntake,
		"security.uid": "900002", "security.gid": "900002",
	}
	if got := devices["otlp"]; !maps.Equal(got, want) {
		t.Errorf("devices.otlp = %v, want %v", got, want)
	}
}

// A proxy that lost its drop of privilege would run as the host's root. One that lost its mode
// would open the socket to every process of the guest. Either is edited back.
func TestAProxyThatLostItsPrivilegeDropOrItsModeIsEdited(t *testing.T) {
	t.Parallel()
	held := strings.Replace(heldGuest, otlpJSON, `"otlp":{"type":"proxy","bind":"instance","listen":"tcp:127.0.0.1:4317","connect":"tcp:127.0.0.1:4319"}`, 1)
	held = strings.Replace(held, sshAgentJSON, strings.Replace(sshAgentJSON, `"0600"`, `"0644"`, 1), 1)
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	head, _, _ := strings.Cut(changes[0].String(), "\n")
	if want := "edit the guest lab: devices.otlp.security.gid, devices.otlp.security.uid, devices.ssh-agent.mode"; head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}

// A device that still connects to SigNoz's intake, past the host's collector, is edited to the
// collector's receiver of the guests.
func TestADeviceToSigNozsIntakeIsEditedToTheCollector(t *testing.T) {
	t.Parallel()
	past := strings.Replace(otlpJSON, handles.GuestsIntake, values.SignozIntake, 1)
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldGuest, otlpJSON, past, 1))}
	changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	head, _, _ := strings.Cut(changes[0].String(), "\n")
	if want := "edit the guest lab: devices.otlp.connect"; head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}
