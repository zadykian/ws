package values

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, text string
		want       Conf
		errs       []Error
	}{
		{"empty", "", Conf{Target: "lan", Slot: "0"}, nil},
		{"values", "WS_TARGET: 'lan'\nWS_SLOT: 3\n", Conf{Target: "lan", Slot: "3"}, nil},
		{"quotes", "WS_SLOT: \"3\"\nWS_TARGET: 'lan'", Conf{Target: "lan", Slot: "3"}, nil},
		{"comments", "# a\n\n  \t# b\n", Conf{Target: "lan", Slot: "0"}, nil},
		{"later line", "WS_SLOT: 1\nWS_SLOT: 2\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{2, "WS_SLOT is set already, on line 1"}}},
		{"empty values", "WS_SLOT:\nWS_TARGET: \"\"\n", Conf{Target: "lan", Slot: "0"}, nil},
		{"a null value", "WS_SLOT: ~\n", Conf{Target: "lan", Slot: "0"}, nil},
		{"cloud", Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "h", "WS_PUBLIC_SSH_PORT", "22"), Conf{Target: "cloud", Slot: "0", PublicAddress: "h", PublicSSHPort: "22"}, nil},
		{"no default port", Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "h", "WS_PUBLIC_SSH_PORT", ""),
			Conf{Target: "cloud", Slot: "0", PublicAddress: "h"},
			[]Error{{0, "every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: add WS_PUBLIC_SSH_PORT"}}},
		{"slot", Text("WS_SLOT", "15"), Conf{Target: "lan", Slot: "15"}, nil},
		{"empty slot", "WS_SLOT:\n", Conf{Target: "lan", Slot: "0"}, nil},
		{"slot past 15", Text("WS_SLOT", "16"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "WS_SLOT=16 is not " + find(t, "WS_SLOT").form}}},
		{"unknown key", Text("WS_NOPE", "1"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_NOPE"}}},
		{"a guest's host", Text("WS_HOST", "ws"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_HOST"}}},
		{"the removed key", Text("WS_HOOK", "me/tools@v1.0.0"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_HOOK"}}},
		{"the removed user", Text("WS_USER", "root"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_USER"}}},
		{"the dropped networks", Text("WS_TUNNEL_NETWORKS", "10.20.0.0/16"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_TUNNEL_NETWORKS"}}},
		{"the dropped resolvers", Text("WS_RESOLVERS", "corp.test=10.20.0.53"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_RESOLVERS"}}},
		{"the old port key", Text("WS_PORT", "51821"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_PORT"}}},
		{"the renamed address and port", Text("WS_REMOTE", "vm.example", "WS_REMOTE_SSH_PORT", "22"),
			Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_REMOTE"}, {2, "unknown key WS_REMOTE_SSH_PORT"}}},
		{"the cable's keys", Text("WS_CABLE_SERVICE", "USB LAN", "WS_CABLE_INTERFACE", "enp5s0"),
			Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_CABLE_SERVICE"}, {2, "unknown key WS_CABLE_INTERFACE"}}},
		{"the removed name", Text("WS_GIT_NAME", "Ada", "WS_GIT_EMAIL", "a@b.c"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_GIT_NAME"}, {2, "unknown key WS_GIT_EMAIL"}}},
		{"not a line", "WS_SLOT\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, oneLine}}},
		{"a lower-case key", "ws_slot: 1\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key ws_slot"}}},
		{"not YAML", "WS_SLOT: a: b\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "not YAML: mapping values are not allowed in this context"}}},
		{"a list", "WS_SLOT: [1]\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "WS_SLOT takes one value, not a list or a table"}}},
		{"the VPN's keys, which the shared secrets hold", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS",
			"a.test"), Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "unknown key WS_IKEWARD_DNS"}, {2, "unknown key WS_IKEWARD_DOMAINS"}}},
		{"the old line", "WS_SLOT=1\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, oneLine}}},
		{"a bare blank", "WS_SLOT: 1 2\n", Conf{Target: "lan", Slot: "0"},
			[]Error{{1, "WS_SLOT=1 2 is not " + find(t, "WS_SLOT").form}}},
		{"CRLF line ends", "WS_TARGET: lan\r\nWS_SLOT: 1\r\n", Conf{Target: "lan", Slot: "1"}, nil},
	}
	for _, tt := range tests {
		// A file that names no public key gets both after its lines, as every server's file holds
		// them.
		if !strings.Contains(tt.text, "WS_PUBLIC_") {
			tt.text = strings.TrimSuffix(tt.text, "\n") + "\n" + way("203.0.113.7", "22022")
			tt.want.PublicAddress, tt.want.PublicSSHPort = "203.0.113.7", "22022"
		}
		got, errs := Parse(tt.text)
		if !reflect.DeepEqual(errs, tt.errs) {
			t.Errorf("%s: errors %v, want %v", tt.name, errs, tt.errs)
		}
		if len(errs) == 0 && got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestLines(t *testing.T) {
	t.Parallel()
	if _, errs := Lines(Text("WS_PUBLIC_SSH_PORT", "22")); len(errs) != 0 {
		t.Errorf("Lines refused a key that goes with another: %v", errs)
	}
	if _, errs := Parse(Text("WS_PUBLIC_SSH_PORT", "22")); len(errs) != 1 {
		t.Errorf("Parse took a key that goes with another: %v", errs)
	}
}

func TestValue(t *testing.T) {
	t.Parallel()
	c, errs := Lines(Text("WS_PUBLIC_ADDRESS", "r.example"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for name, want := range map[string]string{"WS_PUBLIC_ADDRESS": "r.example", "WS_TARGET": "lan", "WS_PUBLIC_SSH_PORT": "", "NOT_A_KEY": ""} {
		if got := c.Value(name); got != want {
			t.Errorf("Value(%s) = %q; want %q", name, got, want)
		}
	}
}
