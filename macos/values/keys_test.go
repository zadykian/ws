package values

import "testing"

// find returns the key named name.
func find(t *testing.T, name string) key {
	for _, k := range keys {
		if k.name == name {
			return k
		}
	}
	t.Fatalf("no key %s", name)
	return key{}
}

func TestHostSlot(t *testing.T) {
	for slot, want := range map[string]string{"": "10.99.0.0/24", "0": "10.99.0.0/24", "1": "10.99.1.0/24", "15": "10.99.15.0/24"} {
		if got := (Conf{Slot: slot}).HostSlot().Net().String(); got != want {
			t.Errorf("slot %q: subnet %s, want %s", slot, got, want)
		}
	}
}

func TestKeys(t *testing.T) {
	tests := []struct {
		key, value string
		want       bool
	}{
		{"WS_TARGET", "cloud", true},
		{"WS_TARGET", "mac-vm", false},
		{"WS_SLOT", "0", true},
		{"WS_SLOT", "15", true},
		{"WS_SLOT", "16", false},
		{"WS_SLOT", "07", false},
		{"WS_SLOT", "-1", false},
		{"WS_SLOT", "+1", false},
		{"WS_REMOTE", "vm.example.com", true},
		{"WS_REMOTE_SSH_PORT", "22", true},
		{"WS_IKEWARD_DNS", "10.20.0.53", true},
		{"WS_IKEWARD_DNS", "10.20.0.53/32", false},
		{"WS_IKEWARD_DNS", "corp.test", false},
		{"WS_IKEWARD_DOMAINS", "corp.test lab.corp.test", true},
		{"WS_IKEWARD_DOMAINS", "Corp.test", false},
		{"WS_IKEWARD_DOMAINS", "corp.test corp.test", false},
		{"WS_IKEWARD_DOMAINS", "corp.test,lab.test", false},
		{"WS_IKEWARD_FLOORS", "10.20.0.0/16 192.0.2.0/24", true},
		{"WS_IKEWARD_FLOORS", "10.20.0.1/16", false},
		{"WS_IKEWARD_FLOORS", "10.99.4.0/24", false},
		{"WS_IKEWARD_FLOORS", "10.77.0.0/30", false},
		{"WS_CABLE_INTERFACE", "enp5s0", true},
		{"WS_CABLE_INTERFACE", "-enp5s0", false},
		{"WS_CABLE_SERVICE", "USB 10/100/1G/2.5G LAN", true},
		{"WS_CABLE_SERVICE", "*Ethernet", false},
	}
	for _, tt := range tests {
		if got := find(t, tt.key).ok(tt.value); got != tt.want {
			t.Errorf("%s=%q: %v, want %v", tt.key, tt.value, got, tt.want)
		}
	}
}

func TestTheDroppedKeysAreUnknown(t *testing.T) {
	for _, name := range []string{"WS_PUBLIC_KEY", "WS_LAN", "WS_LAN_ADDRESS", "WS_TUNNEL_PORT"} {
		_, errs := Parse(Text(name, "x") + "\n")
		if want := "unknown key " + name; len(errs) != 1 || errs[0].Line != 1 || errs[0].Msg != want {
			t.Errorf("%s: %+v, want line 1 %q", name, errs, want)
		}
	}
}
