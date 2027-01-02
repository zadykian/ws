package values

import (
	"strings"
	"testing"
)

func TestIncusDefaults(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.Incus.PoolSource != "" {
		t.Errorf("PoolSource = %q, want none: no partition is the host's to guess", h.Incus.PoolSource)
	}
}

func TestParseHostRefusesABadIncusValue(t *testing.T) {
	t.Parallel()
	for data, want := range map[string]string{
		"WS_INCUS_POOL_SOURCE: sdb1\n":        "as /dev/disk/by-partuuid/ID or /dev/disk/by-id/ID",
		"WS_INCUS_POOL_SOURCE: /dev/sdb1 x\n": "WS_INCUS_POOL_SOURCE",
		"WS_INCUS_POOL_SOURCE: /home/x\n":     "WS_INCUS_POOL_SOURCE",
	} {
		if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseHost(%q) = %v, want %q", data, err, want)
		}
	}
}

func TestParseHostTakesTheHostsSlot(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_SLOT: 2\n"))
	if err != nil || h.Incus.Slot != 2 {
		t.Fatalf("Slot = %v, err = %v, want 2", h.Incus.Slot, err)
	}
	if s := h.Incus.HostSlot(); s.Net().String() != "10.99.16.0/21" {
		t.Errorf("HostSlot = %v, want 10.99.16.0/21", s)
	}
}

func TestSlotDefaultsToZero(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {name: lab, address: 10.99.0.10}\n"))
	if err != nil || h.Incus.Slot != 0 {
		t.Fatalf("a file of guests with no WS_SLOT: Slot = %d, err = %v, want 0", h.Incus.Slot, err)
	}
}

func TestParseHostRefusesABadHostSlot(t *testing.T) {
	t.Parallel()
	for data, want := range map[string]string{
		"WS_SLOT: 16\n":  "WS_SLOT is 16",
		"WS_SLOT: -1\n":  "WS_SLOT is -1",
		"WS_SLOT: two\n": "cannot unmarshal",
	} {
		if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseHost(%q) = %v, want %q", data, err, want)
		}
	}
}

func TestParseHostTakesAnIncusPartition(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_POOL_SOURCE: /dev/disk/by-partuuid/0a1b\n"))
	if err != nil || h.Incus.PoolSource != "/dev/disk/by-partuuid/0a1b" {
		t.Errorf("PoolSource = %q, err = %v, want the partition", h.Incus.PoolSource, err)
	}
}

func TestParseHostTakesAWholeDiskForThePool(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_POOL_SOURCE: /dev/disk/by-id/virtio-ws-pool\n"))
	if err != nil || h.Incus.PoolSource != "/dev/disk/by-id/virtio-ws-pool" {
		t.Errorf("PoolSource = %q, err = %v, want the disk", h.Incus.PoolSource, err)
	}
}

// The slot and Incus's keys are the host's alone: a guest's file that names one is refused.
func TestAGuestsFileRefusesTheSlotAndIncusKeys(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WS_SLOT: 1", "WS_INCUS_POOL_SOURCE: /dev/sdb", "WS_INCUS_GUESTS: []"} {
		name, _, _ := strings.Cut(key, ":")
		if _, err := Parse([]byte(key + "\n")); err == nil || !strings.Contains(err.Error(), "field "+name+" not found") {
			t.Errorf("Parse(%q) = %v, want the key refused", key, err)
		}
		if _, err := ParseHost([]byte(key + "\n")); err != nil {
			t.Errorf("ParseHost(%q) = %v, want the host to take the key", key, err)
		}
	}
}

// The slot alone gives the bridge: its .1, its subnet, and the address as Incus takes it.
func TestTheBridgeTakesTheSlotsFirstAddress(t *testing.T) {
	t.Parallel()
	for file, want := range map[string][3]string{
		"":              {"10.99.0.1/21", "10.99.0.1", "10.99.0.0/21"},
		"WS_SLOT: 2\n":  {"10.99.16.1/21", "10.99.16.1", "10.99.16.0/21"},
		"WS_SLOT: 15\n": {"10.99.120.1/21", "10.99.120.1", "10.99.120.0/21"},
	} {
		h, err := ParseHost([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if got := [3]string{h.Incus.Bridge().String(), h.Incus.BridgeIP().String(), h.Incus.BridgeSubnet()}; got != want {
			t.Errorf("%q: the bridge is %q, want %q", file, got, want)
		}
	}
}
