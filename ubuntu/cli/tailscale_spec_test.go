package cli

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// tailscaleUnits are the units of the role's spec, each a host's alone.
var tailscaleUnits = []string{"state/tailscale-ufw"}

// A guest runs no tailscaled: the tailnet is the host's, and a guest has the host's node.
func TestTailscaleRunsOnTheHostAlone(t *testing.T) {
	for side, v := range sideValues(t) {
		names := specLines(t, side, v)
		for _, name := range tailscaleUnits {
			if slices.Contains(names, name) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, name, slices.Contains(names, name))
			}
		}
	}
	if _, err := os.Stat(rolesDir + "/tailscale/mise.guest.toml"); err == nil {
		t.Error("the role holds a mise.guest.toml: a guest runs no tailscaled")
	}
}

func TestTailscaleUfwOpensItsPortAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/ufw/user.rules"] = []byte("")
	got, err := planned(t, hostSpecs(t, m), "state/tailscale-ufw")
	if want := []string{"ufw allow in from any to any port 41641 proto udp"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

// The key is Tailscale's, pinned by its primary fingerprint, which mise checks before it trusts the
// key. The repository and the key come over HTTPS.
func TestTailscaleAptKeyIsPinned(t *testing.T) {
	text, err := os.ReadFile(rolesDir + "/tailscale/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Apt struct {
				Sources map[string]struct {
					URIs        string `toml:"uris"`
					Key         string `toml:"key"`
					Fingerprint string `toml:"fingerprint"`
				} `toml:"sources"`
			} `toml:"apt"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	s := c.Bootstrap.Apt.Sources["tailscale"]
	if s.URIs != "https://pkgs.tailscale.com/stable/ubuntu" || !strings.HasPrefix(s.Key, "https://pkgs.tailscale.com/") {
		t.Errorf("the source is %+v, want Tailscale's stable repository and key over HTTPS", s)
	}
	if want := "2596 A99E AAB3 3821 893C 0A79 458C A832 957F 5868"; s.Fingerprint != want {
		t.Errorf("the key's fingerprint is %q, want %q", s.Fingerprint, want)
	}
}
