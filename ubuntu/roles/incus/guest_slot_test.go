package incus

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// seedOfSlot1 is the seed that a create at slot 1 wrote.
const seedOfSlot1 = `"cloud-init.network-config":"version: 2\nethernets:\n  eth0:\n    dhcp4: true\n    addresses: [10.99.1.1/32]\n"`

// heldAtSlot1 is heldGuest as a create at slot 1 left it, with no instance named other, which
// the guests then launch.
func heldAtSlot1() string {
	held := strings.Replace(heldGuest, `"name":"other"`, `"name":"foreign"`, 1)
	return strings.Replace(held, `"cloud-init.network-config":"version: 2\n"`, seedOfSlot1, 1)
}

func twoGuests(t *testing.T, labSlot string) []values.Guest {
	other := values.Guest{Name: "other", Address: "10.100.0.11", CPU: 2, Memory: "4GiB", Disk: "100GiB"}
	return []values.Guest{
		resolvedWith(t, lab, "WS_TUNNEL_ADDRESS: "+labSlot+"\n"),
		resolvedWith(t, other, "WS_TUNNEL_ADDRESS: 10.99.3.1/24\n"),
	}
}

func TestGuestsRefuseAHeldGuestWhoseSlotChangedBeforeAnyInstance(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldAtSlot1())}
	steps, err := Guests(t.Context(), m, twoGuests(t, "10.99.2.1/24"), release, &effecttest.Out{})
	if err == nil {
		t.Fatal("err = nil, want the refusal of lab's changed slot")
	}
	for _, want := range []string{"lab", "10.99.1.1", "10.99.2.1", "WS_TUNNEL_ADDRESS in /etc/ws/guests/lab/values.yml", "WS_SLOT in /etc/ws/values.yml", "out of WS_INCUS_GUESTS", "guests remove lab", "old slot still in"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, lacks %q", err, want)
		}
	}
	if steps != nil {
		t.Errorf("steps = %v, want none: other, which Incus lacks, must not be launched", steps)
	}
}

func TestGuestsPlanAHeldGuestAtItsOwnSlot(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldAtSlot1())}
	if _, err := Guests(t.Context(), m, twoGuests(t, "10.99.1.1/24"), release, &effecttest.Out{}); err != nil {
		t.Fatalf("err = %v, want none: lab keeps slot 1", err)
	}
}

func TestAHeldGuestWhoseRouteDiffersAtItsOwnSlotIsStillEdited(t *testing.T) {
	held := strings.Replace(heldAtSlot1(), `"ipv4.routes":"10.99.1.1/32"`, `"ipv4.routes":"10.99.9.9/32"`, 1)
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	steps, err := Guests(t.Context(), m, twoGuests(t, "10.99.1.1/24"), release, &effecttest.Out{})
	if err != nil {
		t.Fatalf("err = %v, want none: the seed names the slot", err)
	}
	changes, err := steps[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
}

// inHostSlot is lab and other in the host's slot 2, each with its tunnel's slot.
func inHostSlot(t *testing.T, labSlot string) []values.Guest {
	host := 2
	guests := twoGuests(t, labSlot)
	for i, g := range guests {
		guests[i] = g.WithHostSlot(&host).Resolve(g.Own())
	}
	return guests
}

func TestAGuestInTheHostsSlotRoutesBothAddressesToItsNICAndHoldsThemInItsSeed(t *testing.T) {
	g := inHostSlot(t, "10.99.1.1/24")[0]
	tunnel, err := g.Resolved()
	if err != nil {
		t.Fatal(err)
	}
	if got := nicKeys(tunnel)["ipv4.routes"]; got != "10.99.1.1/32,10.99.2.10/32" {
		t.Errorf("ipv4.routes = %v, want both addresses", got)
	}
	if got := seedNetwork(tunnel); !strings.Contains(got, "addresses: [10.99.1.1/32, 10.99.2.10/32]") {
		t.Errorf("seed = %q, want both addresses on eth0", got)
	}
	plain := slotted(t, lab)
	if got := nicKeys(plain)["ipv4.routes"]; got != "10.99.1.1/32" || strings.Contains(seedNetwork(plain), ",") {
		t.Errorf("with no host slot: routes %v, seed %q, want the tunnel's address alone", got, seedNetwork(plain))
	}
}

func TestGuestsRefuseAHeldGuestWhoseSeedLacksTheHostsSlotAddress(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldAtSlot1())}
	steps, err := Guests(t.Context(), m, inHostSlot(t, "10.99.1.1/24"), release, &effecttest.Out{})
	if err == nil || steps != nil || !strings.Contains(err.Error(), "10.99.2.10") || !strings.Contains(err.Error(), "guests remove lab") {
		t.Errorf("steps = %v, err = %v, want the seed's lack of 10.99.2.10 refused", steps, err)
	}
}

func TestGuestsPlanAHeldGuestWhoseSeedHoldsBothAddresses(t *testing.T) {
	held := strings.Replace(heldAtSlot1(), "addresses: [10.99.1.1/32]", "addresses: [10.99.1.1/32, 10.99.2.10/32]", 1)
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	if _, err := Guests(t.Context(), m, inHostSlot(t, "10.99.1.1/24")[:1], release, &effecttest.Out{}); err != nil {
		t.Errorf("err = %v, want none: the seed names both", err)
	}
}
