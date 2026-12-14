package values

import (
	"strings"
	"testing"
)

func TestPairs(t *testing.T) {
	vpn := func(dns, domains string) string { return Text("WS_IKEWARD_DNS", dns, "WS_IKEWARD_DOMAINS", domains) }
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
		{"vpn set", vpn("10.20.0.53", "corp.test"), ""},
		{"vpn dns alone", Text("WS_IKEWARD_DNS", "10.20.0.53"), "WS_IKEWARD_DNS and WS_IKEWARD_DOMAINS go together"},
		{"vpn domains alone", Text("WS_IKEWARD_DOMAINS", "corp.test"),
			"WS_IKEWARD_DNS and WS_IKEWARD_DOMAINS go together"},
		{"vpn resolver loopback", vpn("127.0.0.53", "corp.test"),
			"WS_IKEWARD_DNS=127.0.0.53 is no global unicast address: give the VPN's resolver"},
		{"vpn resolver past loopback", vpn("128.0.0.53", "corp.test"), ""},
		{"vpn resolver link-local", vpn("169.254.0.53", "corp.test"),
			"WS_IKEWARD_DNS=169.254.0.53 is no global unicast address"},
		{"vpn resolver past link-local", vpn("169.255.0.53", "corp.test"), ""},
		{"vpn resolver multicast", vpn("224.0.0.53", "corp.test"), "WS_IKEWARD_DNS=224.0.0.53 is no global unicast address"},
		{"vpn resolver below multicast", vpn("223.255.255.53", "corp.test"), ""},
		{"vpn resolver broadcast", vpn("255.255.255.255", "corp.test"),
			"WS_IKEWARD_DNS=255.255.255.255 is no global unicast address"},
		{"vpn resolver below broadcast", vpn("255.255.255.254", "corp.test"), ""},
		{"vpn resolver unspecified", vpn("0.0.0.0", "corp.test"), "WS_IKEWARD_DNS=0.0.0.0 is no global unicast address"},
		{"vpn resolver past unspecified", vpn("0.0.0.1", "corp.test"), ""},
		{"vpn domains of blanks", vpn("10.20.0.53", " \t"), "WS_IKEWARD_DNS and WS_IKEWARD_DOMAINS go together"},
		{"vpn domain beside blanks", vpn("10.20.0.53", " corp.test "), ""},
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
