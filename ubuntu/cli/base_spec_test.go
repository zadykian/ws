package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The swap and vm.swappiness are the kernel's, which a container shares with its host, so base's
// units that set them are tried on the fake machine alone.

const (
	swappinessFile = "/etc/sysctl.d/99-swappiness.conf"
	// live and configured are the commands of service/base-sysctl's drift, as the fake keys them.
	live       = "cat /proc/sys/vm/swappiness"
	configured = `awk -F  *= * $1 == "vm.swappiness" { print $2 } ` + swappinessFile
)

// baseUnits loads the specs of side for its default values on m and u, and returns their units in
// the order they run, with what they say on out.
func baseUnits(t *testing.T, side string, m *effecttest.Machine, u *effecttest.Units) ([]kind.Unit, *effecttest.Out) {
	out := &effecttest.Out{}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: out, Data: sideValues(t)[side], Side: side, Self: selfPath}), out
}

func TestBaseUpgradesFileIsTodays(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("../roles/base/files/20auto-upgrades")
	if err != nil {
		t.Fatal(err)
	}
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	units, _ := baseUnits(t, "guest", m, u)
	applyUnit(t, units, "file/base-upgrades")
	const path = "/etc/apt/apt.conf.d/20auto-upgrades"
	if got := m.Files[path]; !bytes.Equal(got, want) || m.Modes[path] != 0o644 || m.Owners[path] != [2]int{} {
		t.Errorf("the file:\n%s\nmode %o, owner %v; want today's, root's at 644", got, m.Modes[path], m.Owners[path])
	}
	got := applyUnit(t, units, "service/base-unattended-upgrades")
	if want := []string{"enable unattended-upgrades.service", "start unattended-upgrades.service"}; !slices.Equal(got, want) {
		t.Errorf("unattended-upgrades: plan %q, want %q", got, want)
	}
}

// Each side keeps UTC, whatever zone the machine came with.
func TestBaseKeepsEachSideInUTC(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"host", "guest"} {
		m, u := effecttest.NewMachine(), &effecttest.Units{}
		m.Links["/etc/localtime"] = "/usr/share/zoneinfo/Europe/Paris"
		m.Files["/usr/share/zoneinfo/Etc/UTC"] = []byte("tz")
		units, _ := baseUnits(t, side, m, u)
		applyUnit(t, units, "state/base-timezone")
		if got := m.Links["/etc/localtime"]; got != "/usr/share/zoneinfo/Etc/UTC" {
			t.Errorf("the %s's /etc/localtime links to %s, want Etc/UTC's file", side, got)
		}
	}
}

// ws's own night timer upgrades each side, by that side's command. Ubuntu's two timers stop before
// their mask, as a mask of a running timer fails it, and the doctor counts a failed unit.
func TestBaseUpgradesByWssTimerAlone(t *testing.T) {
	t.Parallel()
	const (
		asRoot = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "
		check  = asRoot + "systemctl is-enabled apt-daily.timer apt-daily-upgrade.timer"
		script = `sh -c systemctl stop "$@" && systemctl mask "$@" sh apt-daily.timer apt-daily-upgrade.timer`
	)
	for _, side := range []string{"host", "guest"} {
		m, u := effecttest.NewMachine(), &effecttest.Units{}
		units, _ := baseUnits(t, side, m, u)
		applyUnit(t, units, "service/base-upgrade")
		if s := u.States["ws-upgrade.timer"]; !s.Enabled || !s.Active {
			t.Errorf("the %s's timer is %+v, want it enabled and running", side, s)
		}
		service := string(m.Files["/etc/systemd/system/ws-upgrade.service"])
		if want := "\nExecStart=/usr/local/bin/ws ubuntu " + side + " upgrades run\n"; !strings.Contains(service, want) {
			t.Errorf("the %s's service:\n%s\nwant %q", side, service, want)
		}
		timer := string(m.Files["/etc/systemd/system/ws-upgrade.timer"])
		if want := "\nOnCalendar=*-*-* 00..04:15 UTC\nPersistent=false\n"; !strings.Contains(timer, want) {
			t.Errorf("the %s's timer:\n%s\nwant %q", side, timer, want)
		}
		m.Results[check] = effecttest.Result{Out: []byte("masked\nenabled\n")}
		m.Results[asRoot+script] = effecttest.Result{}
		want := []string{"run " + script + " as root"}
		if got := applyUnit(t, units, "state/base-apt-timers"); !slices.Equal(got, want) {
			t.Errorf("the %s's plan with a timer of Ubuntu's on: %q, want %q", side, got, want)
		}
		m.Results[check] = effecttest.Result{Out: []byte("masked\nmasked\n"), Err: effecttest.ExitError(1)}
		if got := applyUnit(t, units, "state/base-apt-timers"); got != nil {
			t.Errorf("the %s's plan with both masked: %q, want none", side, got)
		}
	}
}

// A restart of the night's run from within the upgrade that it waits for would hold both until ws's
// limit of an hour, so needrestart defers it. needrestart reads the files of conf.d that end in .conf.
func TestBaseKeepsNeedrestartOffTheNightsRun(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"host", "guest"} {
		m := effecttest.NewMachine()
		units, _ := baseUnits(t, side, m, &effecttest.Units{})
		applyUnit(t, units, "file/base-needrestart")
		conf := string(m.Files["/etc/needrestart/conf.d/ws-upgrade.conf"])
		if want := "\n$nrconf{override_rc}{qr(^ws-upgrade\\.service$)} = 0;\n"; !strings.Contains(conf, want) {
			t.Errorf("the %s's file:\n%s\nwant %q", side, conf, want)
		}
	}
}

func TestBaseSwapOffInAContainer(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv", "/run/systemd/container"} {
		m := effecttest.NewMachine()
		m.Files[mark] = nil
		units, out := baseUnits(t, "host", m, &effecttest.Units{})
		for _, name := range []string{"state/base-swap", "service/base-sysctl"} {
			if got := applyUnit(t, units, name); got != nil {
				t.Errorf("%s, %s: plan %q, want none", mark, name, got)
			}
			if !slices.Contains(out.Lines, "say: "+name+`: off on this machine, as its container is "yes"`) {
				t.Errorf("%s, %s: said %q, want the unit off", mark, name, out.Lines)
			}
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool {
			return strings.Contains(c, "/proc/swaps") || strings.Contains(c, "/proc/sys/vm") || strings.HasPrefix(c, "root ")
		}) {
			t.Errorf("%s: calls %q, want no read of the swap or the kernel's settings", mark, m.Calls)
		}
	}
}

// The test reads the spec as the values fill it, and the swap's own tests show that size_mib makes
// the device's size.
func TestBaseSwapTakesTheValuesSize(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../roles/base/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	spec := template.Must(template.New("units.toml.tmpl").Funcs(template.FuncMap{"side": func() string { return "host" }}).Parse(string(text)))
	for yml, want := range map[string]string{
		"WS_BASE_SWAP_SIZE_MIB: 64\n": "swap = { size_mib = 64, hint = ",
		"WS_BASE_SWAP_SIZE_MIB: 0\n":  "swap = { size_mib = 0, hint = ",
		"":                            "swap = { hint = ",
	} {
		v, err := values.Parse([]byte(yml))
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := spec.Execute(&b, v); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "\n"+want) {
			t.Errorf("%q: the spec gives no line %q", yml, want)
		}
	}
}

func TestBaseSysctlRestartsOnDrift(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		now     string
		restart bool
	}{{"60\n", true}, {"10\n", false}} {
		m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{
			"systemd-sysctl.service": {Active: true},
		}}
		m.Results[live] = effecttest.Result{Out: []byte(tc.now)}
		m.Results[configured] = effecttest.Result{Out: []byte("10\n")}
		units, _ := baseUnits(t, "host", m, u)
		applyUnit(t, units, "file/base-swappiness")
		applyUnit(t, units, "service/base-sysctl")
		restarts := 0
		for _, c := range u.Calls {
			if c == "restart systemd-sysctl.service" {
				restarts++
			}
		}
		if want := map[bool]int{true: 1, false: 0}[tc.restart]; restarts != want || len(u.Calls) != want {
			t.Errorf("in force %q: calls %q, want %d restart and nothing else", tc.now, u.Calls, want)
		}
	}
}

func TestBaseSwappinessFileInAContainer(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/.dockerenv"] = nil
	units, _ := baseUnits(t, "guest", m, &effecttest.Units{})
	applyUnit(t, units, "file/base-swappiness")
	got := string(m.Files[swappinessFile])
	if !strings.HasPrefix(got, "# Written by github.com/zadykian/ws") || !strings.HasSuffix(got, "\nvm.swappiness = 10\n") {
		t.Errorf("the file:\n%s\nwant the header and vm.swappiness = 10", got)
	}
}

// realTools runs sed and awk, the commands of waagent's unit, on a file of the test's own, as the
// fake machine cannot say what they do. The rest of the machine stays fake.
type realTools struct {
	*effecttest.Machine
	conf string
}

func (r realTools) Run(ctx context.Context, _ string, args ...string) ([]byte, error) {
	i := slices.IndexFunc(args, func(a string) bool { return a == "sed" || a == "awk" })
	if i < 0 {
		return nil, fmt.Errorf("no sed or awk in %q", args)
	}
	argv := slices.Clone(args[i:])
	for j, a := range argv {
		if a == waagentConf {
			argv[j] = r.conf
		}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // sed or awk, with the unit's own arguments
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	return cmd.Output()
}

func (r realTools) Pass(ctx context.Context, _ bool, name string, args ...string) error {
	_, err := r.Run(ctx, name, args...)
	return err
}

const waagentConf = "/etc/waagent.conf"

// waagent's swap is set off where its config exists, on a host: an image without it plans nothing.
// The edit runs the real sed and awk on a key in each place. The fake machine would give each the
// same result.
func TestBaseWaagentSwapOff(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units := coresUnits(t, m, &effecttest.Units{})
	if got := applyUnit(t, units, "state/base-waagent-swap"); got != nil {
		t.Errorf("plan with no %s = %q, want none", waagentConf, got)
	}
	for name, in := range map[string]string{
		"in the middle":      "A=1\nResourceDisk.EnableSwap=y\nB=2\n",
		"on the last line":   "A=1\nResourceDisk.EnableSwap=y\n",
		"with no final line": "A=1\nResourceDisk.EnableSwap=y",
		"the only line":      "ResourceDisk.EnableSwap=y\n",
		"set twice":          "ResourceDisk.EnableSwap=y\nA=1\n ResourceDisk.EnableSwap = y\n",
		"absent":             "A=1\n",
		"already off":        "A=1\nResourceDisk.EnableSwap=n\n",
	} {
		conf := filepath.Join(t.TempDir(), "waagent.conf")
		if err := os.WriteFile(conf, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		m := effecttest.NewMachine()
		m.Files[waagentConf] = []byte(in)
		units := coresUnits(t, realTools{m, conf}, &effecttest.Units{})
		applyUnit(t, units, "state/base-waagent-swap")
		got, err := os.ReadFile(conf) //nolint:gosec // a temporary path of the test
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(got), "EnableSwap"); n != 1 || !strings.HasSuffix(string(got), "\nResourceDisk.EnableSwap=n\n") && string(got) != "ResourceDisk.EnableSwap=n\n" {
			t.Errorf("%s: %q becomes %q, want one key at n, last", name, in, got)
		}
		if again := applyUnit(t, units, "state/base-waagent-swap"); again != nil {
			t.Errorf("%s: a second plan = %q, want none", name, again)
		}
	}
}
