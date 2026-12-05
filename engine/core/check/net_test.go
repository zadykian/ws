package check

import (
	"net/netip"
	"testing"
)

func TestNetworks(t *testing.T) {
	reserved := []netip.Prefix{netip.MustParsePrefix("10.77.0.0/30"), netip.MustParsePrefix("10.99.0.0/24")}
	tests := []struct {
		in   string
		want bool
	}{
		{"", true},
		{"10.20.0.0/16", true},
		{"10.20.0.0/16 \t172.16.0.0/12", true},
		{"10.20.0.0/16 10.99.0.0/25", false},
		{"10.77.0.0/16", false},
		{"0.0.0.0/0", false},
		{"10.20.0.1/16", false},
		{"10.20.0.0/16,10.30.0.0/16", false},
		{"*", false},
		{"10.20.0.0/16 ws", false},
	}
	for _, tt := range tests {
		if got := Networks(tt.in, reserved...); got != tt.want {
			t.Errorf("Networks(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
