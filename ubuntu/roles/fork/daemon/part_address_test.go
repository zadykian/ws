package daemon

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// startResults gives the machine a, a fork of a that holds addr or none, and a start that goes well.
func startResults(t *testing.T, m *copying, addr string) {
	t.Helper()
	b := Instance{Name: "b", Status: "Running", ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.100.0.11"}}}
	other := Instance{Name: "a-1", Status: "Stopped", ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.100.0.2"}}}
	fork := Instance{Name: "a-2", Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config: map[string]string{KeyID: "900007", KeyParent: "a"}, ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": addr}}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), b, other, fork)}
	m.Results["incus start a-2"] = effecttest.Result{}
	m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	m.Results["incus stop a-2"] = effecttest.Result{}
	m.Results["incus config device unset a-2 eth0 ipv4.address"] = effecttest.Result{}
}

// A start gives the fork the lowest address of the bridge that neither the bridge, a listed guest
// nor any NIC holds, before Incus starts it.
func TestStartGivesAFreeAddressOutsideTheList(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "")
	svc.limits.Reserved = append(svc.limits.Reserved, netip.MustParseAddr("10.100.0.3"))
	set := "incus config device set a-2 eth0 ipv4.address=10.100.0.4"
	m.Results[set] = effecttest.Result{}
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if at := called(m.Calls, "run "+set); at < 0 || at > called(m.Calls, "run incus start a-2") {
		t.Errorf("calls = %q, want %s before the start", m.Calls, set)
	}
}

// A fork that holds an address keeps it: a host's reboot starts it with that one.
func TestStartKeepsAHeldAddress(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "10.100.0.50")
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus config device set") >= 0 {
		t.Errorf("calls = %q, want the held address kept", m.Calls)
	}
}

// A stop frees the fork's address for another fork.
func TestStopFreesIt(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "10.100.0.50")
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	want := []string{"run incus stop a-2", "run incus config device unset a-2 eth0 ipv4.address"}
	calls := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return strings.Contains(c, "user.ws.") || c == "run "+listCommand })
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", m.Calls, want)
	}
}

// A bridge whose every address is held refuses the start, and names the way out.
func TestFreeAddressOfAFullBridge(t *testing.T) {
	bridge := netip.MustParsePrefix("10.100.0.1/30")
	if _, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.100.0.1"): true, netip.MustParseAddr("10.100.0.2"): true}); err == nil {
		t.Error("a full bridge gave an address")
	}
	if got, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.100.0.1"): true}); err != nil || got.String() != "10.100.0.2" {
		t.Errorf("freeAddress = %v, %v, want 10.100.0.2", got, err)
	}
}

// A stop frees the address where a part's Stopped before it fails, and a start that fails before
// the fork runs frees what it gave, so that no stopped fork holds one that another start counts.
func TestAFailedStopOrStartFreesTheAddress(t *testing.T) {
	unset := "run incus config device unset a-2 eth0 ipv4.address"
	failing := Part{Name: "failing", Stopped: func(context.Context, Fork) error { return errors.New("nft refused") }}
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{failing, addressPart(svc)}
	startResults(t, m, "10.100.0.50")
	if err := svc.Stop(t.Context(), forkOf); err == nil || called(m.Calls, unset) < 0 {
		t.Errorf("Stop = %v, calls = %q, want its failure and the address freed", err, m.Calls)
	}
	svc, m, _ = lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "")
	m.Results["incus config device set a-2 eth0 ipv4.address=10.100.0.3"] = effecttest.Result{}
	m.Results["incus start a-2"] = effecttest.Result{Err: effecttest.ExitError(1)}
	if err := svc.Start(t.Context(), forkOf); err == nil || called(m.Calls, unset) < called(m.Calls, "run incus start a-2") {
		t.Errorf("Start = %v, calls = %q, want its failure and the given address freed", err, m.Calls)
	}
}
