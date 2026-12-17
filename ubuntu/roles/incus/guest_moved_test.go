package incus

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// heldLab is heldGuest as incus lists it, with lab's NIC among its expanded devices, and with no
// instance named other, which the guests then launch.
func heldLab() string {
	held := strings.Replace(heldGuest, `"name":"other"`, `"name":"foreign"`, 1)
	return strings.Replace(held, `"expanded_config"`, `"expanded_devices":{"eth0":{"type":"nic","ipv4.address":"10.99.0.10"}},"expanded_config"`, 1)
}

// labAndOther is lab, which heldLab holds, and other, which Incus lacks, both loaded.
func labAndOther(t *testing.T) []values.Guest {
	t.Helper()
	other := values.Guest{Name: "other", Address: "10.99.0.11", CPU: 2, Memory: "4GiB", Disk: "100GiB", Docker: "100GiB"}
	return []values.Guest{resolvedWith(t, lab, ""), resolvedWith(t, other, "")}
}

// stepsWithLabAt gives the count of the steps for labAndOther, with lab listed at address.
func stepsWithLabAt(t *testing.T, address string) (int, error) {
	t.Helper()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldLab())}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	guests := labAndOther(t)
	guests[0].Address = address
	steps, err := Guests(t.Context(), m, guests, release, &effecttest.Out{})
	return len(steps), err
}

// The refusal comes before any instance: other, which Incus lacks, is not launched.
func TestGuestsRefuseAHeldGuestWhoseAddressChanged(t *testing.T) {
	t.Parallel()
	steps, err := stepsWithLabAt(t, "10.99.0.20")
	want := "guest lab holds 10.99.0.10, not the list's 10.99.0.20: write 10.99.0.10 again, " +
		"or take the guest out of WS_INCUS_GUESTS, run ws ubuntu host guests remove lab and list it again"
	if err == nil || err.Error() != want || steps != 0 {
		t.Errorf("Guests = %d steps, %v, want none and %q", steps, err, want)
	}
}

// The ingress ACL is the first object to hold a guest's address, so a changed one is refused there.
// The ACL alone would cut the guest off before Guests refuses it.
func TestTheIngressACLRefusesAHeldGuestWhoseAddressChanged(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(heldLab())}
	guests := labAndOther(t)
	if _, err := IngressACL(t.Context(), m, values.Incus{Guests: guests}); err != nil {
		t.Errorf("at the held address: err = %v, want none", err)
	}
	guests[0].Address = "10.99.0.20"
	if _, err := IngressACL(t.Context(), m, values.Incus{Guests: guests}); err == nil || !strings.Contains(err.Error(), "write 10.99.0.10 again") {
		t.Errorf("at another address: err = %v, want the held one named", err)
	}
}

func TestGuestsPlanAHeldGuestAtItsAddress(t *testing.T) {
	t.Parallel()
	if steps, err := stepsWithLabAt(t, "10.99.0.10"); err != nil || steps == 0 {
		t.Errorf("Guests = %d steps, %v, want lab kept", steps, err)
	}
}

// A stopped fork holds its address until its removal. The refusal comes before the ingress ACL would
// open the fork to the tailnet, and before Incus refuses the launch with no fork named.
func TestANewGuestAtAForksAddressIsRefusedByTheForksName(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.TrimSuffix(heldLab(), "]") +
		`,{"name":"lab-1","status":"Stopped","profiles":["ws-fork"],"config":{"` + handles.ParentKey + `":"lab"},` +
		`"expanded_devices":{"eth0":{"type":"nic","ipv4.address":"10.99.0.254"}}}]`)}
	guests := labAndOther(t)
	guests[1].Address = "10.99.0.254"
	want := "guest other takes 10.99.0.254, which lab-1, a fork of lab, holds: write another address, or remove lab-1"
	if _, err := IngressACL(t.Context(), m, values.Incus{Guests: guests}); err == nil || err.Error() != want {
		t.Errorf("IngressACL = %v, want %q", err, want)
	}
	if steps, err := Guests(t.Context(), m, guests, release, &effecttest.Out{}); err == nil || err.Error() != want || len(steps) != 0 {
		t.Errorf("Guests = %d steps, %v, want none and %q", len(steps), err, want)
	}
}
