package values

import (
	"strconv"
	"strings"
	"testing"
)

func TestSlotAddressIsTheBridgesLastByteInTheHostsSlot(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_SLOT: 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Incus.SlotAddress().String(); got != "10.99.2.1" {
		t.Errorf("SlotAddress = %s, want 10.99.2.1, the bridge 10.100.0.1/24's .1 in slot 2", got)
	}
	h, err = ParseHost([]byte("WS_SLOT: 3\nWS_INCUS_BRIDGE_ADDRESS: 10.100.4.7/16\n"))
	if err != nil || h.Incus.SlotAddress().String() != "10.99.3.7" {
		t.Errorf("SlotAddress = %v, %v; want 10.99.3.7", h.Incus.SlotAddress(), err)
	}
}

// On a bridge wider than /24, a guest's address may end in the bridge's last byte, which would
// give it the host's own address in the slot.
func TestParseHostRefusesAGuestAtTheHostsSlotAddress(t *testing.T) {
	t.Parallel()
	data := "WS_SLOT: 2\nWS_INCUS_BRIDGE_ADDRESS: 10.100.0.1/16\nWS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.5.1}\n"
	_, err := ParseHost([]byte(data))
	want := "WS_INCUS_GUESTS: lab ends in .1, the host's own address in its slot (10.99.2.1): give it another address"
	if err == nil || err.Error() != want {
		t.Errorf("ParseHost = %v, want %q", err, want)
	}
}

// Every address of the first /24 from .10 is taken, so the pick goes on past its edges to
// 10.100.1.1, whose last byte is the host's.
func TestPlaceNeverPicksTheHostsSlotAddress(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_BRIDGE_ADDRESS: 10.100.0.1/16\nWS_INCUS_GUESTS:\n  - {name: main}\n"))
	if err != nil {
		t.Fatal(err)
	}
	var taken []string
	for last := 10; last < 255; last++ {
		taken = append(taken, "10.100.0."+strconv.Itoa(last))
	}
	in, err := h.Incus.Place(Held{Taken: addrs(taken...)})
	if err != nil || addresses(in) != "main 10.100.1.2 picked" {
		t.Errorf("Place = %q, %v; want main at 10.100.1.2, past the host's .1", addresses(in), err)
	}
}

// On a bridge wider than /24, the bridge's address may end in .0 or .255, which would give the host
// a slot's own address or its broadcast.
func TestParseHostRefusesABridgeWhoseLastByteIsNoHosts(t *testing.T) {
	t.Parallel()
	for _, bridge := range []string{"10.100.1.0/16", "10.100.0.255/16"} {
		_, err := ParseHost([]byte("WS_SLOT: 2\nWS_INCUS_BRIDGE_ADDRESS: " + bridge + "\n"))
		if err == nil || !strings.Contains(err.Error(), "a slot's .0 and .255 are no host's") {
			t.Errorf("ParseHost with the bridge %s = %v, want a refusal of its last byte", bridge, err)
		}
	}
}

func TestBridgeIPIsTheBridgesAddressWithoutItsPrefix(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_BRIDGE_ADDRESS: 10.100.4.7/16\n"))
	if err != nil || h.Incus.BridgeIP().String() != "10.100.4.7" {
		t.Errorf("BridgeIP = %v, %v; want 10.100.4.7", h.Incus.BridgeIP(), err)
	}
}
