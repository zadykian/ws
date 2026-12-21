package check

import (
	"strings"
	"testing"
)

func TestChecks(t *testing.T) {
	t.Parallel()
	label63 := strings.Repeat("a", 63)
	tests := []struct {
		name  string
		check func(string) bool
		in    string
		want  bool
	}{
		{"name", Name, "ws.example.com", true},
		{"name one label", Name, "ws", true},
		{"name empty", Name, "", false},
		{"name trailing dot", Name, "ws.example.", false},
		{"name double dot", Name, "ws..example", false},
		{"name leading hyphen", Name, "-ws.example", false},
		{"name trailing hyphen", Name, "ws-.example", false},
		{"name underscore", Name, "w_s.example", false},
		{"name label of 63", Name, label63 + ".example", true},
		{"name label of 64", Name, label63 + "a.example", false},
		{"name of 254", Name, strings.Repeat(label63+".", 3) + strings.Repeat("a", 65), false},
		{"port", Port, "51820", true},
		{"port 1", Port, "1", true},
		{"port 65535", Port, "65535", true},
		{"port 65536", Port, "65536", false},
		{"port 0", Port, "0", false},
		{"port leading zero", Port, "080", false},
		{"port sign", Port, "+80", false},
		{"port empty", Port, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.check(tc.in); got != tc.want {
				t.Errorf("%q: got %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}
