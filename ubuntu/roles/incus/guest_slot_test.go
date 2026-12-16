package incus

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/ubuntu/values"
)

// seedOfSlot1 is the seed that a create in the host's slot 1 wrote for lab.
const seedOfSlot1 = `"cloud-init.network-config":"version: 2\nethernets:\n  eth0:\n    dhcp4: true\n    addresses: [10.99.1.10/32]\n"`

// heldAtSlot1 is heldGuest as a create in slot 1 left it, with no instance named other, which
// the guests then launch.
func heldAtSlot1() string {
	held := strings.Replace(heldGuest, `"name":"other"`, `"name":"foreign"`, 1)
	return strings.Replace(held, `"cloud-init.network-config":"version: 2\n"`, seedOfSlot1, 1)
}

// guestsInSlot is lab and other, loaded, in the host's slot s.
func guestsInSlot(t *testing.T, s slot.Slot) []values.Guest {
	other := values.Guest{Name: "other", Address: "10.100.0.11", CPU: 2, Memory: "4GiB", Disk: "100GiB", Docker: "100GiB"}
	return []values.Guest{
		resolvedWith(t, lab, "").WithHostSlot(s),
		resolvedWith(t, other, "").WithHostSlot(s),
	}
}

func TestGuestsRefuseAHeldGuestWhoseHostSlotChangedBeforeAnyInstance(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldAtSlot1())}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, guestsInSlot(t, 2), release, &effecttest.Out{})
	if err == nil {
		t.Fatal("err = nil, want the refusal of lab's changed slot")
	}
	for _, want := range []string{"lab", "10.99.1.10", "10.99.2.10", "the old WS_SLOT", "guests remove lab"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, lacks %q", err, want)
		}
	}
	if steps != nil {
		t.Errorf("steps = %v, want none: other, which Incus lacks, must not be launched", steps)
	}
}

func TestGuestsPlanAHeldGuestInItsOwnSlot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldAtSlot1())}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	if _, err := Guests(t.Context(), m, guestsInSlot(t, 1), release, &effecttest.Out{}); err != nil {
		t.Fatalf("err = %v, want none: lab keeps slot 1", err)
	}
}

func TestAHeldGuestWhoseRouteDiffersInItsOwnSlotIsStillEdited(t *testing.T) {
	t.Parallel()
	held := strings.Replace(heldAtSlot1(), `"ipv4.routes":"10.99.1.10/32"`, `"ipv4.routes":"10.99.9.9/32"`, 1)
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, guestsInSlot(t, 1), release, &effecttest.Out{})
	if err != nil {
		t.Fatalf("err = %v, want none: the seed names the slot", err)
	}
	changes, err := steps[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
}

func TestAGuestInTheHostsSlotGetsItsAddressThereAsARouteOnItsNIC(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Inputs[0], "ipv4.routes: 10.99.1.10/32") {
		t.Errorf("the NIC lacks the route of its address in the host's slot:\n%s", m.Inputs[0])
	}
}

func TestGuestsMakeTheInstanceOfAGuestInTheHostsSlotWithItsRoutedAddress(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	guest := resolvedWith(t, lab, "").WithHostSlot(3)
	alias, err := Image{M: m}.Alias(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus launch local:"+alias+" lab"] = effecttest.Result{}
	steps, err := Guests(t.Context(), m, []values.Guest{guest}, release, &effecttest.Out{})
	if err != nil || len(steps) != firstInstance+10 {
		t.Fatalf("steps = %d, err = %v", len(steps), err)
	}
	changes, err := steps[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ipv4.routes: 10.99.3.10/32", "addresses: [10.99.3.10/32]"} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the guest's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
}
