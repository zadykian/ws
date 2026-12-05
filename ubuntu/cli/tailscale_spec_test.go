package cli

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// tailscaleUnits are the role's two units, a host's alone.
var tailscaleUnits = []string{"state/tailscale-ufw", "state/tailscale-up"}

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

// tailscaleUp is the unit's command, which a run state starts as root.
const tailscaleUp = asRoot + selfPath + " ubuntu host tailscale up"

// The unit runs the command where its --check fails, and not where it passes.
func TestTailscaleUpUnitRunsTheCommandWhereItsCheckFails(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[tailscaleUp+" --check"] = effecttest.Result{Err: errors.New("to do")}
	m.Results[tailscaleUp] = effecttest.Result{}
	units, _ := cableUnits(t, m, "---\n")
	if got := applyUnit(t, units, "state/tailscale-up"); len(got) != 1 {
		t.Errorf("changes %q, want the one run", got)
	}
	if !slices.Contains(m.Calls, "run "+tailscaleUp) {
		t.Errorf("calls %q, want the command run", m.Calls)
	}

	m = effecttest.NewMachine()
	m.Results[tailscaleUp+" --check"] = effecttest.Result{}
	units, _ = cableUnits(t, m, "---\n")
	if got := applyUnit(t, units, "state/tailscale-up"); got != nil {
		t.Errorf("changes %q, want none where the check passes", got)
	}
}

// The join comes after the port, and after the package and tailscaled, which mise's lines set up.
func TestTailscaleUpRunsAfterThePort(t *testing.T) {
	before(t, "state/tailscale-ufw", "state/tailscale-up")
}
