package cli

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// namesUnits are the names role's units, a host's alone.
var namesUnits = []string{"file/names-netdev", "file/names-network", "service/names", "state/names-ufw"}

const namesService = "/etc/systemd/system/ws-names.service"

// namesMachine is a host of slot 9, on the default bridge 10.100.0.1/24, named name.
func namesMachine(name string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte(name + "\n")
	for _, d := range []string{"/etc", "/etc/systemd", "/etc/systemd/system", "/etc/systemd/network"} {
		m.Dirs[d] = 0o755
	}
	return m
}

// The host answers its own names: a guest runs no names service.
func TestNamesRunOnTheHostAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		names := specLines(t, side, v)
		for _, name := range namesUnits {
			if slices.Contains(names, name) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, name, slices.Contains(names, name))
			}
		}
	}
	if _, err := os.Stat(rolesDir + "/names/mise.guest.toml"); err == nil {
		t.Error("the role holds a mise.guest.toml: a guest runs no names service")
	}
}

// ufw lets DNS in on the tailnet's interface to the slot address alone, so no guest reaches it.
func TestNamesLetDNSInFromTheTailnetToTheSlotAddressAlone(t *testing.T) {
	t.Parallel()
	got, err := planned(t, hostSpecs(t, effecttest.NewMachine()), "state/names-ufw")
	want := []string{"ufw allow in on tailscale0 from any to 10.99.0.1 port 53"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

func TestNamesPutTheSlotAddressOnTheDummyLink(t *testing.T) {
	t.Parallel()
	m := namesMachine("box")
	units := slotUnits(t, m)
	applyUnit(t, units, "file/names-netdev")
	applyUnit(t, units, "file/names-network")
	if netdev := string(m.Files["/etc/systemd/network/ws-names.netdev"]); !strings.Contains(netdev, "Name=ws-names\nKind=dummy\n") {
		t.Errorf("the .netdev:\n%s", netdev)
	}
	if network := string(m.Files["/etc/systemd/network/ws-names.network"]); !strings.Contains(network, "Name=ws-names\n") ||
		!strings.Contains(network, "Address=10.99.9.1/32\n") {
		t.Errorf("the .network:\n%s", network)
	}
}

func TestNamesServiceAnswersTheHostsZoneOnTheSlotAddress(t *testing.T) {
	t.Parallel()
	m := namesMachine("runner-1")
	units := slotUnits(t, m)
	if got := applyUnit(t, units, "service/names"); len(got) == 0 {
		t.Fatal("first plan is empty, want the unit written and started")
	}
	text := string(m.Files[namesService])
	exec := "ExecStart=/usr/sbin/dnsmasq --keep-in-foreground --pid-file= --conf-file=/dev/null --user=dnsmasq " +
		"--bind-dynamic --listen-address=10.99.9.1 --no-resolv --no-hosts --address=/runner-1.internal/10.99.9.1 " +
		"--local=/runner-1.internal/ --local-ttl=300\n"
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") || !strings.Contains(text, exec) ||
		!strings.Contains(text, "After=systemd-networkd.service\n") {
		t.Errorf("%s:\n%s", namesService, text)
	}
	if got := applyUnit(t, units, "service/names"); got != nil {
		t.Errorf("second plan %q, want none", got)
	}
}

// The host's name reaches dnsmasq's flags and each name under it. So a name that is no DNS label
// fails the plan, as an empty one does.
func TestNamesServiceRefusesAHostsNameThatIsNoLabel(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Bad_Name": `/etc/hostname holds "Bad_Name", no DNS label of lower case: rename the host with hostnamectl`,
		"":         "/etc/hostname is empty",
	} {
		m := namesMachine(name)
		units := slotUnits(t, m)
		i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "service/names" })
		if _, err := units[i].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: plan = %v, want %q", name, err, want)
		}
		if _, ok := m.Files[namesService]; ok {
			t.Errorf("%q: the unit was written", name)
		}
	}
}
