package base

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/work"
)

// The commands that read apt's stamps, as the fake keys them.
const (
	updateStamp  = "date -u -r /var/lib/apt/periodic/update-success-stamp +%F"
	upgradeStamp = "date -u -r /var/lib/apt/periodic/upgrade-stamp +%F"
	rebootCall   = "run systemctl reboot"
)

// apt is systemd with apt's daily services, each of which moves its stamp to night, but for those of
// fails, which end in 0 all the same. reboot makes an upgrade ask for a reboot.
type apt struct {
	effecttest.Units
	m      *effecttest.Machine
	night  string
	fails  string
	reboot bool
}

func (a *apt) Start(ctx context.Context, name string) error {
	stamp := map[string]string{"apt-daily.service": updateStamp, "apt-daily-upgrade.service": upgradeStamp}[name]
	if name != a.fails {
		a.m.Results[stamp] = effecttest.Result{Out: []byte(a.night + "\n")}
		if a.reboot && stamp == upgradeStamp {
			a.m.Files[rebootRequired] = nil
		}
	}
	return a.Units.Start(ctx, name)
}

var (
	idle   = work.Report{}
	busy   = work.Report{Items: []work.Item{{Machine: "main", What: "claude, pid 7, in a Rex pane"}}}
	failed = work.Report{Err: errors.New("no answer")}
)

const (
	busyWhy   = "main: claude, pid 7, in a Rex pane"
	failedWhy = "the probe failed: no answer"
)

// machineOf is an idle machine whose stamps are of the day before, with ws's own process in /proc.
func machineOf() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/proc"], m.Dirs["/proc/900"], m.Dirs["/var/lib/ws"] = 0o555, 0o555, 0o755
	m.Links["/proc/self"] = "900"
	m.Files[bootID] = []byte("one\n")
	addProc(m, "900", "ws", "/system.slice/ws-upgrade.service")
	for _, stamp := range []string{updateStamp, upgradeStamp} {
		m.Results[stamp] = effecttest.Result{Out: []byte("2026-12-23\n")}
	}
	m.Results["systemctl reboot"] = effecttest.Result{}
	return m
}

func addProc(m *effecttest.Machine, pid, name, cgroup string) {
	m.Dirs["/proc/"+pid] = 0o555
	m.Files["/proc/"+pid+"/stat"] = []byte(pid + " (" + name + ") S 1 " + pid + " " + pid + " 0 -1\n")
	m.Files["/proc/"+pid+"/cgroup"] = []byte("0::" + cgroup + "\n")
	m.Files["/proc/"+pid+"/cmdline"] = []byte(name + "\x00")
}

// at returns the hour of the night whose date is the day of December 2026.
func at(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 15, 0, 0, time.UTC) }

// host returns a host's run on m at now, whose probes answer in turn.
func host(m *effecttest.Machine, u *apt, now time.Time, probes ...work.Report) Night {
	u.m, u.night = m, date(now)
	return Night{M: m, U: u, Reboots: true, Now: now, Probe: func(context.Context) work.Report {
		r := probes[0]
		probes = probes[1:]
		return r
	}}
}

func run(t *testing.T, n Night) []string {
	t.Helper()
	lines, err := n.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

// A run upgrades an idle machine alone. It reboots a host alone, where that is due, the upgrade is
// done and a second probe finds it idle too.
func TestRunUpgradesAndRebootsAnIdleMachine(t *testing.T) {
	t.Parallel()
	both := []string{"start apt-daily.service", "start apt-daily-upgrade.service"}
	const done, now, waits = "the upgrade is done", "the host reboots now", "the reboot waits: "
	for _, c := range []struct {
		name    string
		probes  []work.Report
		guest   bool
		due     bool
		fails   string
		stamped bool
		starts  []string
		lines   []string
	}{
		{name: "nothing asks for a reboot", probes: []work.Report{idle}, starts: both, lines: []string{done}},
		{name: "the upgrade asks for one", probes: []work.Report{idle, idle}, due: true, starts: both,
			lines: []string{done, waits + "the host was told to reboot", now}},
		{name: "work starts during the upgrade", probes: []work.Report{idle, busy}, due: true, starts: both,
			lines: []string{done, waits + busyWhy}},
		{name: "the second probe fails", probes: []work.Report{idle, failed}, due: true, starts: both,
			lines: []string{done, waits + failedWhy}},
		{name: "work runs", probes: []work.Report{busy}, due: true,
			lines: []string{"the upgrade waits: " + busyWhy, waits + busyWhy}},
		{name: "the probe fails", probes: []work.Report{failed}, lines: []string{"the upgrade waits: " + failedWhy}},
		{name: "a guest never reboots", probes: []work.Report{idle}, guest: true, due: true, starts: both, lines: []string{done}},
		{name: "no list comes in", probes: []work.Report{idle}, due: true, fails: "apt-daily.service", starts: both[:1],
			lines: []string{"the upgrade waits: apt-daily.service did not succeed: apt-get update says why",
				waits + "the upgrade comes first"}},
		{name: "a package fails", probes: []work.Report{idle}, due: true, fails: "apt-daily-upgrade.service", starts: both,
			lines: []string{"the upgrade waits: apt-daily-upgrade.service did not succeed: /var/log/unattended-upgrades says why",
				waits + "the upgrade comes first"}},
		{name: "the upgrade is done tonight", probes: []work.Report{idle}, stamped: true, lines: []string{done}},
		{name: "work runs after the upgrade", probes: []work.Report{busy}, stamped: true, lines: []string{done}},
	} {
		m, u := machineOf(), &apt{fails: c.fails}
		if c.due {
			m.Files[rebootRequired] = nil
		}
		n := host(m, u, at(24, 2), c.probes...)
		n.Reboots = !c.guest
		if c.stamped {
			m.Results[updateStamp], m.Results[upgradeStamp] = effecttest.Result{Out: []byte("2026-12-24\n")}, effecttest.Result{Out: []byte("2026-12-24\n")}
		}
		if got := run(t, n); !slices.Equal(got, c.lines) {
			t.Errorf("%s: lines %q, want %q", c.name, got, c.lines)
		}
		if !slices.Equal(u.Calls, c.starts) {
			t.Errorf("%s: systemd's calls %q, want %q", c.name, u.Calls, c.starts)
		}
		if got, want := slices.Contains(m.Calls, rebootCall), slices.Contains(c.lines, now); got != want {
			t.Errorf("%s: rebooted %v, want %v", c.name, got, want)
		}
	}
}

// The upgrade itself may bring the need for a reboot, which the same run then meets.
func TestRunRebootsForItsOwnUpgrade(t *testing.T) {
	t.Parallel()
	m := machineOf()
	run(t, host(m, &apt{reboot: true}, at(24, 2), idle, idle))
	if !slices.Contains(m.Calls, rebootCall) {
		t.Errorf("calls %q, want the reboot", m.Calls)
	}
}

// A guest's upgrade, the host's first setup and the one of the secrets' fetch are no work, but a reboot
// would cut each.
func TestRunWaitsForUpkeep(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, cgroup, held string }{
		{"unattended-upgr", "/lxc.payload.main/system.slice/apt-daily-upgrade.service", "main: unattended-upgr, pid 50, changes packages"},
		{"mise", "/system.slice/ws-secrets-fetch.service", "this machine: mise, pid 50, in the secrets' fetch, which may set the host up"},
		{"ws", "/system.slice/ws-first-setup.service", "this machine: ws, pid 50, in the host's first setup"},
	} {
		m := machineOf()
		m.Files[rebootRequired] = nil
		addProc(m, "50", c.name, c.cgroup)
		want := []string{"the upgrade is done", "the reboot waits: " + c.held}
		if got := run(t, host(m, &apt{}, at(24, 2), idle, idle)); !slices.Equal(got, want) || slices.Contains(m.Calls, rebootCall) {
			t.Errorf("lines %q, calls %q; want %q and no reboot", got, m.Calls, want)
		}
	}
}

// A run by hand may pass midnight, so stamps of the next day tell its success. A stamp of a clock that
// was years ahead tells none.
func TestRunReadsTheDayOfAStamp(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ night, want string }{
		{"2026-12-25", "the upgrade is done"},
		{"2036-01-01", "the upgrade waits: apt-daily.service did not succeed: apt-get update says why"},
	} {
		m, u := machineOf(), &apt{}
		n := host(m, u, time.Date(2026, 12, 24, 23, 55, 0, 0, time.UTC), idle)
		u.night = c.night
		if got := run(t, n); !slices.Equal(got, []string{c.want}) {
			t.Errorf("stamps of %s: lines %q, want %q", c.night, got, c.want)
		}
	}
}

// A reboot that logind refuses still waits, by its error.
func TestRunKeepsARefusedReboot(t *testing.T) {
	t.Parallel()
	m := machineOf()
	m.Files[rebootRequired] = nil
	m.Results["systemctl reboot"] = effecttest.Result{Err: errors.New("Operation inhibited\nby x")}
	run(t, host(m, &apt{}, at(24, 2), idle, idle))
	w, err := loadWaits(m)
	if want := (wait{Nights: 1, Last: at(24, 2), Why: "systemctl reboot failed: Operation inhibited by x"}); err != nil || w.Reboot != want {
		t.Errorf("the reboot's wait = %+v, %v; want %+v", w.Reboot, err, want)
	}
}

// A long list of work names its first pieces, and counts the rest.
func TestHoldsNamesFivePieces(t *testing.T) {
	t.Parallel()
	r := work.Report{}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		r.Items = append(r.Items, work.Item{Machine: name, What: "make"})
	}
	if got, want := holds(r), "a: make; b: make; c: make; d: make; e: make; and 2 more"; got != want {
		t.Errorf("holds = %q, want %q", got, want)
	}
}
