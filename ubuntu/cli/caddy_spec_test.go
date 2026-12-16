package cli

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// caddyUnits are the caddy role's units, a host's alone, in their order.
var caddyUnits = []string{"deb/caddy", "state/caddy-root", "service/caddy", "state/caddy-ufw"}

const (
	caddyfile   = "/etc/caddy/Caddyfile"
	caddyDropIn = "/etc/systemd/system/caddy.service.d/ws.conf"
)

// caddyMachine is namesMachine, whose caddy takes the new Caddyfile.
func caddyMachine(name string) *effecttest.Machine {
	m := namesMachine(name)
	m.Dirs["/etc/caddy"] = 0o755
	m.Results["/usr/bin/caddy adapt --config "+caddyfile+".ws-check --adapter caddyfile"] = effecttest.Result{}
	return m
}

// Caddy ends TLS on the host: a guest runs none.
func TestCaddyRunsOnTheHostAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		names := specLines(t, side, v)
		for _, name := range caddyUnits {
			if slices.Contains(names, name) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, name, slices.Contains(names, name))
			}
		}
	}
	if _, err := os.Stat(rolesDir + "/caddy/mise.guest.toml"); err == nil {
		t.Error("the role holds a mise.guest.toml: a guest runs no Caddy")
	}
}

// Caddy binds the slot address, which the names role puts on its link, and its first start finds
// the root that the Caddyfile reads.
func TestCaddyUnitsRunAfterTheNamesInTheirOrder(t *testing.T) {
	t.Parallel()
	before(t, "service/names", caddyUnits...)
	for i := 1; i < len(caddyUnits); i++ {
		before(t, caddyUnits[i-1], caddyUnits[i])
	}
}

func TestCaddyLetsHTTPSInFromTheTailnetToTheSlotAddressAlone(t *testing.T) {
	t.Parallel()
	got, err := planned(t, hostSpecs(t, effecttest.NewMachine()), "state/caddy-ufw")
	want := []string{"ufw allow in on tailscale0 from any to 10.99.0.1 port 443 proto tcp"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

func TestCaddyServesTheHostsZoneOnTheSlotAddress(t *testing.T) {
	t.Parallel()
	m := caddyMachine("runner-1")
	units := slotUnits(t, m)
	if got := applyUnit(t, units, "service/caddy"); len(got) == 0 {
		t.Fatal("first plan is empty, want the files written and Caddy started")
	}
	text := string(m.Files[caddyfile])
	for _, line := range []string{
		"\tskip_install_trust\n", "\tauto_https disable_redirects\n", "\tdefault_bind 10.99.9.1\n",
		"\t\t\t\tcert /etc/caddy/ws-root.crt\n", "\t\t\t\tkey /run/credentials/caddy.service/caddy-root-key\n",
		"\n*.runner-1.internal {\n", "\tbind 10.99.9.1\n", "\t\t\tca ws\n",
		"\t\treverse_proxy {re.split.2}.incus:{re.split.1} {\n", "\t\t\t\tresolvers 10.100.0.1\n", "\t\t\t\tlocal_address 10.99.9.1\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("%s lacks %q:\n%s", caddyfile, line, text)
		}
	}
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") {
		t.Errorf("%s has no header:\n%s", caddyfile, text)
	}
	if dropIn := string(m.Files[caddyDropIn]); !strings.Contains(dropIn, "\nLoadCredentialEncrypted=caddy-root-key\n") {
		t.Errorf("%s:\n%s", caddyDropIn, dropIn)
	}
	if got := applyUnit(t, units, "service/caddy"); got != nil {
		t.Errorf("second plan %q, want none", got)
	}
}

// The split takes the port and the machine from the first label, as Caddy's Go regexp does. A name
// that starts with no letter, as _gateway, the bridge's own address, matches nothing.
func TestCaddySplitsTheFirstLabelIntoAPortAndAMachine(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	applyUnit(t, slotUnits(t, m), "service/caddy")
	found := regexp.MustCompile(`@split vars_regexp \{labels\.2\} (\S+)\n`).FindStringSubmatch(string(m.Files[caddyfile]))
	if found == nil {
		t.Fatalf("no split in:\n%s", m.Files[caddyfile])
	}
	split := regexp.MustCompile(found[1])
	for label, want := range map[string][]string{
		"8080-main": {"8080", "main"}, "5173-my-box": {"5173", "my-box"}, "3000-review2": {"3000", "review2"},
		"8080-_gateway": nil, "_gateway": nil, "www": nil, "8080": nil, "main-8080": nil, "8080-Main": nil, "-main": nil,
	} {
		got := split.FindStringSubmatch(label)
		if got != nil {
			got = got[1:]
		}
		if !slices.Equal(got, want) {
			t.Errorf("split %q = %q, want %q", label, got, want)
		}
	}
}

// The roles' routes come before the split, so that a role's name wins over a guest's port.
func TestCaddyImportsTheRolesRoutesBeforeTheSplit(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	applyUnit(t, slotUnits(t, m), "service/caddy")
	text := string(m.Files[caddyfile])
	route, split := strings.Index(text, "\timport /etc/caddy/routes.d/*.caddy\n"), strings.Index(text, "\thandle @split {\n")
	if route < 0 || split < 0 || route > split || route < strings.Index(text, "\n*.box.internal {\n") {
		t.Errorf("the import at %d, the split at %d, want the import first in the site:\n%s", route, split, text)
	}
}

func TestCaddyRefusesAHostsNameThatIsNoLabel(t *testing.T) {
	t.Parallel()
	m := caddyMachine("Bad_Name")
	units := slotUnits(t, m)
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "service/caddy" })
	if _, err := units[i].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "no DNS label of lower case") {
		t.Errorf("plan = %v, want the name refused", err)
	}
	if _, ok := m.Files[caddyfile]; ok {
		t.Error("the Caddyfile was written")
	}
}
