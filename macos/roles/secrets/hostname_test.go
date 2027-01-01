package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

func TestCheckHostname(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"ws", "ws-a1", "1", "nano", "fleet", "local", "default", strings.Repeat("a", 63)} {
		if err := secrets.CheckHostname(h); err != nil {
			t.Errorf("CheckHostname(%q) gives %v", h, err)
		}
	}
	for _, h := range []string{"Ws", "ws.lan", "-ws", "ws-", "ws_a", "", strings.Repeat("a", 64)} {
		if err := secrets.CheckHostname(h); err == nil || !strings.Contains(err.Error(), "run hostnamectl hostname NAME on that host") {
			t.Errorf("CheckHostname(%q) gives %v, want the hint", h, err)
		}
	}
}

// servers add gives its host the server's name as hostname, which enroll then checks. The names are
// each string of up to four of the characters, alone and at the end of a name of the longest length.
func TestCheckHostnameTakesEachServersName(t *testing.T) {
	t.Parallel()
	tails := []string{""}
	names := []string{"nano", "backup", "fleet", "default", "first", "key"}
	for range 4 {
		var longer []string
		for _, s := range tails {
			for _, c := range []string{"a", "z", "0", "9", "-", "_", ".", "A"} {
				longer = append(longer, s+c)
			}
		}
		tails = longer
		for _, s := range tails {
			names = append(names, s, strings.Repeat("a", 12-len(s))+s)
		}
	}
	taken := 0
	for _, n := range names {
		if !values.IsName(n) {
			continue
		}
		taken++
		if err := secrets.CheckHostname(n); err != nil {
			t.Errorf("IsName takes %q, and CheckHostname gives %v", n, err)
		}
	}
	if taken < 100 {
		t.Errorf("IsName takes %d of %d names, want 100 at least", taken, len(names))
	}
}
