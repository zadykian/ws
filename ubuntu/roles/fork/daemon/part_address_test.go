package daemon

import (
	"fmt"
	"net/netip"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// addressed is a stopped fork of a whose NIC holds addr, or none.
func addressed(name, addr string) Instance {
	return Instance{Name: name, Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config:          map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"},
		ExpandedDevices: map[string]map[string]string{nic: {"type": "nic", "ipv4.address": addr}}}
}

// startResults gives the machine a, a fork of a that holds addr or none, and a start that goes
// well.
func startResults(t *testing.T, m *copying, addr string) {
	t.Helper()
	b := Instance{Name: "b", Status: "Running", ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.99.0.11"}}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), b, addressed("a-1", "10.99.0.2"), addressed("a-2", addr))}
	m.Results["incus start a-2"] = effecttest.Result{}
	m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	m.Results["incus stop --timeout 30 a-2"] = effecttest.Result{}
}

// A start gives the fork the highest address of the bridge that neither the bridge, a listed guest
// nor any NIC holds, before Incus starts it.
func TestStartGivesAFreeAddressOutsideTheList(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "")
	svc.limits.Reserved = append(svc.limits.Reserved, netip.MustParseAddr("10.99.0.254"))
	set := "incus config device set a-2 eth0 ipv4.address=10.99.0.253"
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
	startResults(t, m, "10.99.0.50")
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus config device set") >= 0 {
		t.Errorf("calls = %q, want the held address kept", m.Calls)
	}
}

// A fork that was started keeps its address over a stop: neither the stop nor the next start edits
// its device. Another fork's first start takes the next free address.
func TestAStoppedForkKeepsItsAddress(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "10.99.0.254")
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus config device") >= 0 {
		t.Errorf("calls = %q, want the address kept", m.Calls)
	}
	second := "incus config device set a-3 eth0 ipv4.address=10.99.0.253"
	for _, c := range []string{second, "incus start a-3", "incus exec a-3 -- sh -c " + incusrole.ReadyScript} {
		m.Results[c] = effecttest.Result{}
	}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), addressed("a-2", "10.99.0.254"), addressed("a-3", ""))}
	if err := svc.Start(t.Context(), Fork{Name: "a-3", ID: 900006, Parent: "a"}); err != nil || called(m.Calls, "run "+second) < 0 {
		t.Errorf("Start = %v, calls = %q, want %s", err, m.Calls, second)
	}
}

// A failed start leaves the fork the address that it gave, which the next start takes again.
func TestAFailedStartLeavesTheAddress(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	startResults(t, m, "")
	m.Results["incus config device set a-2 eth0 ipv4.address=10.99.0.254"] = effecttest.Result{}
	m.Results["incus start a-2"] = effecttest.Result{Err: effecttest.ExitError(1)}
	if err := svc.Start(t.Context(), forkOf); err == nil || called(m.Calls, "run incus config device unset") >= 0 {
		t.Errorf("Start = %v, calls = %q, want its failure and the address kept", err, m.Calls)
	}
}

// With every address held, by stopped forks too, a fork's first start fails before Incus starts it.
// The caller reads why, and that a removal frees one.
func TestAStartWithNoFreeAddressSaysToRemoveAFork(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{addressPart(svc)}
	svc.limits.Bridge = netip.MustParsePrefix("10.99.0.9/29")
	all := []Instance{guestA(), addressed("a-2", "")}
	for n := 11; n < 15; n++ {
		all = append(all, addressed(fmt.Sprintf("a-%d", n), fmt.Sprintf("10.99.0.%d", n)))
	}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	f := failIn(svc.startHeld(t.Context(), func(string) {}, "a-2"))
	if f.Exit != wire.ExitTempFail || f.Message != "every address of 10.99.0.8/29 is held: remove a fork" {
		t.Errorf("fail = %+v, want exit 75 and the way out", f)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no start", m.Calls)
	}
}

// A fork takes the highest free address. A host's run gives a new guest the lowest free from .10,
// so a fork that starts between two of its units leaves that pick free.
func TestFreeAddressTakesTheHighest(t *testing.T) {
	t.Parallel()
	bridge := netip.MustParsePrefix("10.99.0.1/24")
	held := map[netip.Addr]bool{netip.MustParseAddr("10.99.0.1"): true, netip.MustParseAddr("10.99.0.254"): true}
	if got, err := freeAddress(bridge, held); err != nil || got.String() != "10.99.0.253" {
		t.Errorf("freeAddress = %v, %v, want 10.99.0.253", got, err)
	}
}

// A bridge whose every address is held refuses the start, and names the way out.
func TestFreeAddressOfAFullBridge(t *testing.T) {
	t.Parallel()
	bridge := netip.MustParsePrefix("10.99.0.1/30")
	if _, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.99.0.1"): true, netip.MustParseAddr("10.99.0.2"): true}); err == nil {
		t.Error("a full bridge gave an address")
	}
	if got, err := freeAddress(bridge, map[netip.Addr]bool{netip.MustParseAddr("10.99.0.1"): true}); err != nil || got.String() != "10.99.0.2" {
		t.Errorf("freeAddress = %v, %v, want 10.99.0.2", got, err)
	}
}
