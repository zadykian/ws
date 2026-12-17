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

// startResults gives the machine a, a fork of a that holds addr or none, and a start that goes
// well.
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

// A start gives the fork the highest address of the bridge that neither the bridge, a listed guest
// nor any NIC holds, before Incus starts it.
func TestStartGivesAFreeAddressOutsideTheList(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "")
	svc.limits.Reserved = append(svc.limits.Reserved, netip.MustParseAddr("10.100.0.254"))
	set := "incus config device set a-2 eth0 ipv4.address=10.100.0.253"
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
	t.Parallel()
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
	t.Parallel()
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

// A fork takes the highest free address. A host's run gives a new guest the lowest free from .10,
// so a fork that starts between two of its units leaves that pick free.
func TestFreeAddressTakesTheHighest(t *testing.T) {
	t.Parallel()
	bridge := netip.MustParsePrefix("10.100.0.1/24")
	held := map[netip.Addr]bool{netip.MustParseAddr("10.100.0.1"): true, netip.MustParseAddr("10.100.0.254"): true}
	if got, err := freeAddress(bridge, held); err != nil || got.String() != "10.100.0.253" {
		t.Errorf("freeAddress = %v, %v, want 10.100.0.253", got, err)
	}
}

// A bridge whose every address is held refuses the start, and names the way out.
func TestFreeAddressOfAFullBridge(t *testing.T) {
	t.Parallel()
	bridge := netip.MustParsePrefix("10.100.0.1/30")
	if _, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.100.0.1"): true, netip.MustParseAddr("10.100.0.2"): true}); err == nil {
		t.Error("a full bridge gave an address")
	}
	if got, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.100.0.1"): true}); err != nil || got.String() != "10.100.0.2" {
		t.Errorf("freeAddress = %v, %v, want 10.100.0.2", got, err)
	}
}

// A stop frees the address where a part's Stopped before it fails. A start that fails before the
// fork runs frees what it gave. No stopped fork so holds one that another start counts.
func TestAFailedStopOrStartFreesTheAddress(t *testing.T) {
	t.Parallel()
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
	m.Results["incus config device set a-2 eth0 ipv4.address=10.100.0.254"] = effecttest.Result{}
	m.Results["incus start a-2"] = effecttest.Result{Err: effecttest.ExitError(1)}
	if err := svc.Start(t.Context(), forkOf); err == nil || called(m.Calls, unset) < called(m.Calls, "run incus start a-2") {
		t.Errorf("Start = %v, calls = %q, want its failure and the given address freed", err, m.Calls)
	}
}
