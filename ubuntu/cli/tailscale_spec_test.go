package cli

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// tailscaleUnits are the role's units, a host's alone.
var tailscaleUnits = []string{"state/tailscale-up", "file/tailscaled-oom"}

// A guest runs no tailscaled: the tailnet is the host's, and a guest has the host's node.
func TestTailscaleRunsOnTheHostAlone(t *testing.T) {
	t.Parallel()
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

// The key is Tailscale's, pinned by its primary fingerprint, which mise checks before it trusts the
// key. The repository and the key come over HTTPS.
func TestTailscaleAptKeyIsPinned(t *testing.T) {
	t.Parallel()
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
	if !regexp.MustCompile(`^([0-9A-F]{4} ){9}[0-9A-F]{4}$`).MatchString(s.Fingerprint) {
		t.Errorf("the key's fingerprint is %q, want an OpenPGP key's 40 hex digits in groups of 4", s.Fingerprint)
	}
}

// unattended-upgrades moves Tailscale's package, as nothing else does. The pattern names the
// repository's Origin, and the suite is the machine's codename, as the source's is.
func TestTailscaleUpgradesAllowTheRepository(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(rolesDir + "/tailscale/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Files map[string]struct {
				Source string `toml:"source"`
			} `toml:"files"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	f, ok := c.Bootstrap.Files["/etc/apt/apt.conf.d/52unattended-upgrades-tailscale"]
	if !ok {
		t.Fatal("the role writes no file for unattended-upgrades")
	}
	conf, err := os.ReadFile(rolesDir + "/tailscale/" + f.Source)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"origin=Tailscale,codename=${distro_codename}";`; !strings.Contains(string(conf), want) {
		t.Errorf("%s lacks %s", f.Source, want)
	}
}
