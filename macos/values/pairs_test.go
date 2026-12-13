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
		{"port alone", Text("WS_REMOTE_SSH_PORT", "22"), "WS_REMOTE_SSH_PORT needs WS_REMOTE"},
		{"cloud", Text("WS_TARGET", "cloud"), "WS_TARGET=cloud needs WS_REMOTE"},
		{"cloud with a port alone", Text("WS_TARGET", "cloud", "WS_REMOTE_SSH_PORT", "2222"),
			"WS_TARGET=cloud needs WS_REMOTE"},
		{"cloud ok", Text("WS_TARGET", "cloud", "WS_REMOTE", "a.b", "WS_REMOTE_SSH_PORT", "22"), ""},
		{"cloud at the default port", Text("WS_TARGET", "cloud", "WS_REMOTE", "a.b"), ""},
		{"cloud with a cable", Text(
			"WS_TARGET", "cloud",
			"WS_REMOTE", "a.b",
			"WS_REMOTE_SSH_PORT", "22",
			"WS_CABLE_INTERFACE", "en1",
		), "WS_TARGET=cloud takes no WS_CABLE_INTERFACE: drop them"},
		{"lan with a remote", Text("WS_TARGET", "lan", "WS_REMOTE", "a.b"),
			"WS_TARGET=lan takes no WS_REMOTE: drop them"},
		{"lan with a remote and its port", Text("WS_TARGET", "lan", "WS_REMOTE", "a.b", "WS_REMOTE_SSH_PORT", "22"),
			"WS_TARGET=lan takes no WS_REMOTE and WS_REMOTE_SSH_PORT: drop them"},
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
			"which ikeward refuses on macOS: give its /31, 10.40.0.0/31"},
		{"ikeward floor wider than ikeward's bound", Text("WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS",
			"corp.test", "WS_IKEWARD_FLOORS", "10.20.0.0/16 172.0.0.0/7"), "WS_IKEWARD_FLOORS's 172.0.0.0/7 is " +
			"wider than /8, which ikeward refuses: give a /8 or narrower"},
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
