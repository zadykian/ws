package wifi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const (
	net  = "/sys/class/net"
	rule = "/etc/udev/rules.d/90-ws-wifi.rules"
	// asRoot is the line by which a run state calls a command as root, without the caller's session.
	asRoot = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "
	check  = asRoot + rolestest.Self + " ubuntu host wifi --check"
)

// errDue is the check's failure where a link saves power.
var errDue = errors.New("exit status 1")

var units = []string{"packages/wifi", "file/wifi-rule", "state/wifi-power-save"}

// load loads the role's spec on a machine with a wireless link, wlp4s0, where wireless is set.
func load(t *testing.T, wireless bool) (*effecttest.Machine, []kind.Unit) {
	m, us := rolestest.Units(t, rolestest.Specs(t, "wifi/units.toml.tmpl", "wifi/files/packages.tmpl", "wifi/files/ws-wifi.rules"))
	m.Dirs[net] = 0o755
	m.Dirs[net+"/enp5s0"] = 0o755
	for _, d := range []string{"/etc", "/etc/udev", "/etc/udev/rules.d"} {
		m.Dirs[d] = 0o755
	}
	if wireless {
		m.Dirs[net+"/wlp4s0"] = 0o755
		m.Dirs[net+"/wlp4s0/wireless"] = 0o755
	}
	return m, us
}

func TestIwComesFirstThenTheRuleThenTheLinks(t *testing.T) {
	t.Parallel()
	if _, us := load(t, true); !slices.Equal(kind.Names(us), units) {
		t.Errorf("order = %q, want %q", kind.Names(us), units)
	}
}

func TestAWirelessHostTakesIwTheRuleAndPowerSaveOff(t *testing.T) {
	t.Parallel()
	m, us := load(t, true)
	m.Packages = effecttest.Packages{}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "packages/wifi")); len(got) != 1 || !strings.Contains(got[0], "iw") {
		t.Errorf("packages plan = %q, want iw installed", got)
	}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/wifi-rule")); !slices.Equal(got, []string{"create " + rule}) {
		t.Errorf("rule plan = %q", got)
	}
	m.Results[check] = effecttest.Result{Err: errDue}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "state/wifi-power-save")); len(got) != 1 || !strings.Contains(got[0], "ubuntu host wifi") {
		t.Errorf("power save plan = %q, want the command", got)
	}
	m.Results[check] = effecttest.Result{}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "state/wifi-power-save")); len(got) != 0 {
		t.Errorf("with power save off, plan = %q, want none", got)
	}
}

// A host with no wireless link, as a cloud VM, and a container each take none of the role.
func TestEachUnitIsOffWithoutAWirelessLinkOrInAContainer(t *testing.T) {
	t.Parallel()
	for name, wireless := range map[string]bool{"no wireless link": false, "a container": true} {
		m, us := load(t, wireless)
		if name == "a container" {
			m.Files["/run/systemd/container"] = []byte("lxc\n")
		}
		for _, u := range units {
			if got := rolestest.Changes(t, rolestest.Unit(t, us, u)); len(got) != 0 {
				t.Errorf("%s: %s plans %q, want nothing", name, u, got)
			}
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "iw") || strings.Contains(c, "apt") }) {
			t.Errorf("%s: calls %q, want no iw and no apt", name, m.Calls)
		}
	}
}

// The rule runs iw on each wireless link that the kernel adds, by its name after the rename.
func TestTheRuleTurnsPowerSaveOffOnEachAddedWirelessLink(t *testing.T) {
	t.Parallel()
	text := string(rolestest.Specs(t, "wifi/files/ws-wifi.rules")["wifi/files/ws-wifi.rules"].Data)
	want := `ACTION=="add", SUBSYSTEM=="net", ENV{DEVTYPE}=="wlan", RUN+="/usr/sbin/iw dev $name set power_save off"`
	if lines := strings.Split(strings.TrimSpace(text), "\n"); lines[len(lines)-1] != want || !strings.HasPrefix(lines[0], "# Written by github.com/zadykian/ws") {
		t.Errorf("rule = %q, want the header and %q", text, want)
	}
}
