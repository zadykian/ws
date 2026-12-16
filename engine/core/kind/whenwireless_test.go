package kind

import (
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// sysfsNet is a machine whose /sys/class/net holds the links, the wireless ones with their
// directory wireless, and bonding_masters, the file that the bonding driver adds there.
func sysfsNet(links []string, wireless ...string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs[netDevices] = 0o755
	m.Files[netDevices+"/bonding_masters"] = nil
	for _, l := range links {
		m.Dirs[netDevices+"/"+l] = 0o755
	}
	for _, l := range wireless {
		m.Dirs[netDevices+"/"+l] = 0o755
		m.Dirs[netDevices+"/"+l+"/wireless"] = 0o755
	}
	return m
}

// statFails is a machine whose Stat of a path in errs fails with its error, as Linux's does
// below a file with ENOTDIR.
type statFails struct {
	*effecttest.Machine
	errs map[string]error
}

func (s statFails) Stat(path string) (effect.Info, error) {
	if err, ok := s.errs[path]; ok {
		return effect.Info{}, &fs.PathError{Op: "stat", Path: path, Err: err}
	}
	return s.Machine.Stat(path)
}

func TestWhenWirelessHoldsWhereALinkIsWireless(t *testing.T) {
	t.Parallel()
	m := sysfsNet([]string{"enp5s0", "lo"}, "wlp4s0")
	if got, _ := planGated(t, m, `{ wireless = "yes" }`); got == nil {
		t.Error("wlp4s0 is wireless: plan = none, want the file")
	}
	got, said := planGated(t, m, `{ wireless = "!yes" }`)
	if got != nil || !slices.Contains(said, `say: file/a: off on this machine, as its wireless is "yes"`) {
		t.Errorf("wlp4s0 with !yes: plan = %q, said %q; want none, and why", got, said)
	}
}

func TestWhenWirelessIsOffWithNoWirelessLink(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]*effecttest.Machine{
		"wired links alone": sysfsNet([]string{"enp5s0", "lo"}),
		"no sysfs":          effecttest.NewMachine(),
	} {
		got, said := planGated(t, m, `{ wireless = "yes" }`)
		if got != nil || !slices.Contains(said, `say: file/a: off on this machine, as its wireless is not "yes"`) {
			t.Errorf("%s: plan = %q, said %q; want none, and why", name, got, said)
		}
		if got, _ := planGated(t, m, `{ wireless = "!yes" }`); got == nil {
			t.Errorf("%s with !yes: plan = none, want the file", name)
		}
	}
}

func TestWhenWirelessRefusesAnotherWant(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for _, want := range []string{"no", "wlan0", "!no"} {
		_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": gatedFile(`{ wireless = "` + want + `" }`), "r/a": "x"}))
		if err == nil || !strings.Contains(err.Error(), `when: wireless "`+want+`" is not of the form ^yes$`) {
			t.Errorf("load with wireless %q = %v, want it refused", want, err)
		}
	}
}

// Linux's stat below bonding_masters fails with ENOTDIR, which names no link, not a fault.
func TestWirelessLinksListsTheWirelessOnesAlone(t *testing.T) {
	t.Parallel()
	m := sysfsNet([]string{"enp5s0", "lo"}, "wlx0a", "wlp4s0")
	notDir := statFails{m, map[string]error{netDevices + "/bonding_masters/wireless": syscall.ENOTDIR}}
	links, err := WirelessLinks(notDir)
	if want := []string{"wlp4s0", "wlx0a"}; err != nil || !slices.Equal(links, want) {
		t.Errorf("links = %q, %v; want %q", links, err, want)
	}
}

func TestWirelessLinksFailsOnAnotherError(t *testing.T) {
	t.Parallel()
	m := statFails{sysfsNet([]string{"enp5s0"}), map[string]error{netDevices + "/enp5s0/wireless": syscall.EACCES}}
	if links, err := WirelessLinks(m); err == nil || !strings.Contains(err.Error(), "enp5s0/wireless") {
		t.Errorf("links = %q, err = %v; want the stat's error", links, err)
	}
}
