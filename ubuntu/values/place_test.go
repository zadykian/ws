package values

import (
	"net/netip"
	"strings"
	"testing"
)

// placeList parses a host of the guests, each a flow mapping, and places them by held.
func placeList(t *testing.T, held Held, guests ...string) (Incus, error) {
	t.Helper()
	h, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {" + strings.Join(guests, "}\n  - {") + "}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return h.Incus.Place(held)
}

// addresses gives each guest's name, address and whether Place picked it.
func addresses(in Incus) string {
	var parts []string
	for _, g := range in.Guests {
		mark := ""
		if g.Picked() {
			mark = " picked"
		}
		parts = append(parts, g.Name+" "+g.Address+mark)
	}
	return strings.Join(parts, ", ")
}

func addrs(list ...string) []netip.Addr {
	var out []netip.Addr
	for _, a := range list {
		out = append(out, netip.MustParseAddr(a))
	}
	return out
}

func TestPlaceKeepsAWrittenAddress(t *testing.T) {
	t.Parallel()
	held := Held{Guests: map[string]netip.Addr{"lab": netip.MustParseAddr("10.100.0.20")}, Taken: addrs("10.100.0.20")}
	in, err := placeList(t, held, "name: lab, address: 10.100.0.30")
	if err != nil || addresses(in) != "lab 10.100.0.30" {
		t.Errorf("Place = %q, %v, want the written address", addresses(in), err)
	}
}

func TestPlaceKeepsAHeldGuestsNIC(t *testing.T) {
	t.Parallel()
	held := Held{Guests: map[string]netip.Addr{"review": netip.MustParseAddr("10.100.0.10")}, Taken: addrs("10.100.0.10")}
	in, err := placeList(t, held, "name: main", "name: review")
	if err != nil || addresses(in) != "main 10.100.0.11 picked, review 10.100.0.10" {
		t.Errorf("Place = %q, %v, want review kept at .10 and main picked after it", addresses(in), err)
	}
}

func TestPlacePicksTheLowestFreeFromTen(t *testing.T) {
	t.Parallel()
	held := Held{Guests: map[string]netip.Addr{}, Taken: addrs("10.100.0.2", "10.100.0.10", "10.100.0.12")}
	in, err := placeList(t, held, "name: main", "name: review")
	if err != nil || addresses(in) != "main 10.100.0.11 picked, review 10.100.0.13 picked" {
		t.Errorf("Place = %q, %v, want the forks' .10 and .12 left", addresses(in), err)
	}
	in, err = placeList(t, Held{}, "name: main", "name: review")
	if err != nil || addresses(in) != "main 10.100.0.10 picked, review 10.100.0.11 picked" {
		t.Errorf("Place with nothing held = %q, %v, want .10 and .11", addresses(in), err)
	}
}

func TestPlaceSkipsAnAddressAnotherGuestWrites(t *testing.T) {
	t.Parallel()
	in, err := placeList(t, Held{}, "name: main", "name: lab, address: 10.100.0.10")
	if err != nil || addresses(in) != "main 10.100.0.11 picked, lab 10.100.0.10" {
		t.Errorf("Place = %q, %v, want main past lab's written .10", addresses(in), err)
	}
}

func TestPlaceRefusesAWrittenAddressThatAnotherGuestHolds(t *testing.T) {
	t.Parallel()
	held := Held{Guests: map[string]netip.Addr{"main": netip.MustParseAddr("10.100.0.10")}, Taken: addrs("10.100.0.10")}
	_, err := placeList(t, held, "name: main", "name: lab, address: 10.100.0.10")
	if err == nil || !strings.Contains(err.Error(), "lab writes 10.100.0.10, which the guest main holds") {
		t.Errorf("Place = %v, want lab's address refused", err)
	}
}

// A placed list that Incus then holds places the same again, so a second run plans nothing.
func TestPlaceIsStable(t *testing.T) {
	t.Parallel()
	first, err := placeList(t, Held{Taken: addrs("10.100.0.10")}, "name: main", "name: review", "name: lab, address: 10.100.0.40")
	if err != nil {
		t.Fatal(err)
	}
	held := Held{Guests: map[string]netip.Addr{}, Taken: addrs("10.100.0.10")}
	for _, g := range first.Guests {
		held.Guests[g.Name] = netip.MustParseAddr(g.Address)
		held.Taken = append(held.Taken, netip.MustParseAddr(g.Address))
	}
	second, err := placeList(t, held, "name: review", "name: main", "name: lab, address: 10.100.0.40")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range second.Guests {
		if g.Picked() || held.Guests[g.Name].String() != g.Address {
			t.Errorf("second place: %s at %s, picked %t; want its first %s", g.Name, g.Address, g.Picked(), held.Guests[g.Name])
		}
	}
}

// After WS_INCUS_BRIDGE_ADDRESS changes, a held guest's address sits outside the bridge's: the
// refusal names the guest that Incus holds, and an address that keeps its last byte.
func TestPlaceRefusesAHeldGuestOutsideAMovedBridge(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_BRIDGE_ADDRESS: 10.101.0.1/24\nWS_INCUS_GUESTS:\n  - {name: main}\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Incus.Place(Held{Guests: map[string]netip.Addr{"main": netip.MustParseAddr("10.100.0.10")}, Taken: addrs("10.100.0.10")})
	if err == nil || err.Error() != "WS_INCUS_GUESTS: Incus holds the guest main at 10.100.0.10, outside the bridge's subnet 10.101.0.0/24: "+
		"write it an address in that subnet, as 10.101.0.10, which keeps its address in the host's slot" {
		t.Errorf("Place = %v, want main refused with 10.101.0.10 named", err)
	}
}

// The refusal names no address that another guest writes or whose last byte another takes: the
// values with it written would fail to load.
func TestPlaceNamesNoAddressAnotherGuestTakes(t *testing.T) {
	t.Parallel()
	for _, lab := range []string{"10.101.0.10", "10.101.0.20"} {
		h, err := ParseHost([]byte("WS_INCUS_BRIDGE_ADDRESS: 10.101.0.1/24\nWS_INCUS_GUESTS:\n  - {name: main}\n  - {name: lab, address: " + lab + "}\n"))
		if err != nil {
			t.Fatal(err)
		}
		held := map[string]netip.Addr{"main": netip.MustParseAddr("10.100.0." + strings.TrimPrefix(lab, "10.101.0."))}
		_, err = h.Incus.Place(Held{Guests: held, Taken: addrs(held["main"].String())})
		if err == nil || err.Error() != "WS_INCUS_GUESTS: Incus holds the guest main at "+held["main"].String()+
			", outside the bridge's subnet 10.101.0.0/24: write it an address in that subnet" {
			t.Errorf("lab at %s: Place = %v, want main refused with no address named", lab, err)
		}
	}
}

func TestPlaceRefusesAFullBridge(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_BRIDGE_ADDRESS: 10.100.0.1/28\nWS_INCUS_GUESTS:\n  - {name: main}\n  - {name: lab}\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Incus.Place(Held{Taken: addrs("10.100.0.10", "10.100.0.11", "10.100.0.12", "10.100.0.13", "10.100.0.14")})
	if err == nil || !strings.Contains(err.Error(), "no address of 10.100.0.0/28 is free from .10 for main: write one") {
		t.Errorf("Place = %v, want a full bridge refused", err)
	}
	in, err := h.Incus.Place(Held{Taken: addrs("10.100.0.10", "10.100.0.11", "10.100.0.12", "10.100.0.13")})
	if err == nil || !strings.Contains(err.Error(), "for lab") {
		t.Errorf("Place = %q, %v, want main on .14 and lab refused", addresses(in), err)
	}
}
