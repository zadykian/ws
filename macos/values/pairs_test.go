package values

import (
	"strings"
	"testing"
)

func TestPairs(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, text, want string }{
		{"port alone", Text("WS_PUBLIC_SSH_PORT", "22"), "WS_PUBLIC_SSH_PORT needs WS_PUBLIC_ADDRESS"},
		{"cloud", Text("WS_TARGET", "cloud"), "WS_TARGET=cloud needs WS_PUBLIC_ADDRESS"},
		{"cloud with a port alone", Text("WS_TARGET", "cloud", "WS_PUBLIC_SSH_PORT", "2222"),
			"WS_TARGET=cloud needs WS_PUBLIC_ADDRESS"},
		{"cloud ok", Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "a.b", "WS_PUBLIC_SSH_PORT", "22"), ""},
		{"cloud at the default port", Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "a.b"), ""},
		{"cloud with a cable", Text(
			"WS_TARGET", "cloud",
			"WS_PUBLIC_ADDRESS", "a.b",
			"WS_PUBLIC_SSH_PORT", "22",
			"WS_CABLE_INTERFACE", "en1",
		), "WS_TARGET=cloud takes no WS_CABLE_INTERFACE: drop them"},
		{"lan with a public address", Text("WS_TARGET", "lan", "WS_PUBLIC_ADDRESS", "a.b"),
			"WS_TARGET=lan takes no WS_PUBLIC_ADDRESS: drop them"},
		{"lan with a public address and its port", Text("WS_TARGET", "lan", "WS_PUBLIC_ADDRESS", "a.b", "WS_PUBLIC_SSH_PORT", "22"),
			"WS_TARGET=lan takes no WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: drop them"},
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
