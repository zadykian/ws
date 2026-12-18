package values

import (
	"strings"
	"testing"
)

func TestPairs(t *testing.T) {
	t.Parallel()
	need := "every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: add "
	tests := []struct{ name, text, want string }{
		{"no way", "", need + "WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT"},
		{"port alone", Text("WS_PUBLIC_SSH_PORT", "22022"), need + "WS_PUBLIC_ADDRESS"},
		{"address alone", Text("WS_PUBLIC_ADDRESS", "203.0.113.7"), need + "WS_PUBLIC_SSH_PORT"},
		{"cloud with no port", Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "a.b"), need + "WS_PUBLIC_SSH_PORT"},
		{"cloud with a port alone", Text("WS_TARGET", "cloud", "WS_PUBLIC_SSH_PORT", "2222"), need + "WS_PUBLIC_ADDRESS"},
		{"cloud ok", Text("WS_TARGET", "cloud") + way("a.b", "22"), ""},
		{"lan ok", Text("WS_TARGET", "lan") + way("203.0.113.7", "22022"), ""},
		{"the default target ok", way("203.0.113.7", "22022"), ""},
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
