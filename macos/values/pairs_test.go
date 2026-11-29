package values

import (
	"strings"
	"testing"
)

func TestPairs(t *testing.T) {
	ikeward := func(dns, domains, floors string) string {
		return Text("WS_IKEWARD_DNS", dns, "WS_IKEWARD_DOMAINS", domains, "WS_IKEWARD_FLOORS", floors)
	}
	tests := []struct{ name, text, want string }{
		{"lan alone", Text("WS_LAN", "10.88.0.0/24"), "WS_LAN and WS_LAN_ADDRESS go together"},
		{"address alone", Text("WS_LAN_ADDRESS", "10.88.0.2"), "WS_LAN and WS_LAN_ADDRESS go together"},
		{"lan and address", Text("WS_LAN", "10.88.0.0/24", "WS_LAN_ADDRESS", "10.88.0.2"), ""},
		{"network's own", Text("WS_LAN", "10.88.0.0/24", "WS_LAN_ADDRESS", "10.88.0.0"), "WS_LAN_ADDRESS=10.88.0.0 is not a host's"},
		{"outside", Text("WS_LAN", "10.88.0.0/24", "WS_LAN_ADDRESS", "10.89.0.2"), "inside WS_LAN, 10.88.0.0/24"},
		{"port alone", Text("WS_REMOTE_PORT", "22"), "WS_REMOTE_PORT needs WS_REMOTE"},
		{"cloud", Text("WS_TARGET", "cloud"), "WS_TARGET=cloud needs WS_REMOTE and WS_REMOTE_PORT"},
		{"cloud ok", Text("WS_TARGET", "cloud", "WS_REMOTE", "a.b", "WS_REMOTE_PORT", "22"), ""},
		{"cloud with lan", Text(
			"WS_TARGET", "cloud",
			"WS_REMOTE", "a.b",
			"WS_REMOTE_PORT", "22",
			"WS_LAN", "10.88.0.0/24",
			"WS_LAN_ADDRESS", "10.88.0.2",
			"WS_CABLE_PORT", "en1",
		), "has another target's key: WS_LAN WS_CABLE_PORT (macos"},
		{"ikeward set", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
			"WS_IKEWARD_FLOORS", "10.20.0.0/16"), ""},
		{"ikeward dns alone", Text("WS_IKEWARD_DNS", "10.20.0.53"),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"ikeward no floors", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS", "corp.test"),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"ikeward floors alone", Text("WS_IKEWARD_FLOORS", "10.20.0.0/16"),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"ikeward dns outside", Text("WS_IKEWARD_DNS", "10.30.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
			"WS_IKEWARD_FLOORS", "10.20.0.0/16 10.40.0.0/16"), "WS_IKEWARD_DNS=10.30.0.53 is in no floor of WS_IKEWARD_FLOORS"},
		{"ikeward floor a /32", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
			"WS_IKEWARD_FLOORS", "10.20.0.0/16 10.40.0.1/32"), "WS_IKEWARD_FLOORS's 10.40.0.1/32 is a /32, " +
			"which ikeward refuses on macOS: a grant's route would replace it: give its /31, 10.40.0.0/31"},
		{"ikeward floor wider than ikeward's bound", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS",
			"corp.test", "WS_IKEWARD_FLOORS", "10.20.0.0/16 172.0.0.0/7"), "WS_IKEWARD_FLOORS's 172.0.0.0/7 is " +
			"wider than /8, which ikeward refuses: it would take the VPN server's own traffic"},
		{"ikeward floor at ikeward's bound", Text("WS_IKEWARD_DNS", "11.0.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
			"WS_IKEWARD_FLOORS", "11.0.0.0/8 10.40.0.0/31"), ""},
		{"ikeward floor twice", ikeward("10.20.0.53", "corp.test", "10.20.0.0/16 10.40.0.0/16 10.20.0.0/16"),
			"WS_IKEWARD_FLOORS's 10.20.0.0/16 is given twice, which ikeward refuses: give each floor once"},
		{"ikeward floor inside another", ikeward("10.20.0.53", "corp.test", "10.20.0.0/16 10.20.0.0/17"), ""},
		{"ikeward resolver loopback", ikeward("127.0.0.53", "corp.test", "127.0.0.0/8"),
			"WS_IKEWARD_DNS=127.0.0.53 is no global unicast address, which ikeward refuses"},
		{"ikeward resolver past loopback", ikeward("128.0.0.53", "corp.test", "128.0.0.0/8"), ""},
		{"ikeward resolver link-local", ikeward("169.254.0.53", "corp.test", "169.254.0.0/16"),
			"WS_IKEWARD_DNS=169.254.0.53 is no global unicast address"},
		{"ikeward resolver past link-local", ikeward("169.255.0.53", "corp.test", "169.255.0.0/16"), ""},
		{"ikeward resolver multicast", ikeward("224.0.0.53", "corp.test", "224.0.0.0/8"),
			"WS_IKEWARD_DNS=224.0.0.53 is no global unicast address"},
		{"ikeward resolver below multicast", ikeward("223.255.255.53", "corp.test", "223.0.0.0/8"), ""},
		{"ikeward resolver broadcast", ikeward("255.255.255.255", "corp.test", "255.255.255.254/31"),
			"WS_IKEWARD_DNS=255.255.255.255 is no global unicast address"},
		{"ikeward resolver below broadcast", ikeward("255.255.255.254", "corp.test", "255.255.255.254/31"), ""},
		{"ikeward resolver unspecified", ikeward("0.0.0.0", "corp.test", "0.0.0.0/8"),
			"WS_IKEWARD_DNS=0.0.0.0 is no global unicast address"},
		{"ikeward resolver past unspecified", ikeward("0.0.0.1", "corp.test", "0.0.0.0/8"), ""},
		{"ikeward domains of blanks", ikeward("10.20.0.53", " \t", "10.20.0.0/16"),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"ikeward domain beside blanks", ikeward("10.20.0.53", " corp.test ", "10.20.0.0/16"), ""},
		{"ikeward floors of blanks", ikeward("10.20.0.53", "corp.test", " "),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"ikeward floor beside blanks", ikeward("10.20.0.53", "corp.test", " 10.20.0.0/16 "), ""},
		{"ikeward domain resolved elsewhere", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS",
			"corp.test", "WS_IKEWARD_FLOORS", "10.20.0.0/16", "WS_RESOLVERS", "corp.test=10.20.0.99"),
			"WS_IKEWARD_DOMAINS's corp.test is a WS_RESOLVERS domain too, which lacks WS_IKEWARD_DNS=10.20.0.53"},
		{"ikeward domain resolved alike", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS",
			"corp.test", "WS_IKEWARD_FLOORS", "10.20.0.0/16", "WS_RESOLVERS",
			"corp.test=10.20.0.99,10.20.0.53 other.test=10.20.0.1"), ""},
		{"ikeward on a guest", Text("WS_HOST", "box", "WS_IKEWARD_DNS", "10.20.0.53"),
			"WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"},
		{"signing alone", Text("WS_GIT_SIGNING_PUB_KEY", "~/k.pub"), ""},
		{"agent alone", Text("WS_IDENTITY_AGENT", "~/a.sock"), "WS_IDENTITY_AGENT needs WS_IDENTITY_PUB_KEY"},
	}
	for _, tt := range tests {
		_, errs := Parse(tt.text + "\n")
		switch {
		case tt.want == "" && len(errs) != 0:
			t.Errorf("%s: refused: %v", tt.name, errs)
		case tt.want != "" && (len(errs) != 1 || errs[0].Line != 0 || !strings.Contains(errs[0].Msg, tt.want)):
			t.Errorf("%s: %v, want %q", tt.name, errs, tt.want)
		}
	}
}
