package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/base"
	"github.com/zadykian/ws/ubuntu/roles/docker"
)

// bootIDFile is where the kernel names its boot.
const bootIDFile = "/proc/sys/kernel/random/boot_id"

// A run that finds work changes nothing and exits 0. It keeps what held it, by the probe of its side:
// the host's finds its guests' work too.
func TestUpgradesRunKeepsWhatHeldIt(t *testing.T) {
	t.Parallel()
	const scope = "/system.slice/ws-run-0123456789abcdef.scope"
	for side, c := range map[string]struct{ cgroup, held string }{
		"host":  {"/lxc.payload.main-1" + scope, "main-1: make, pid 50, in a command of fork exec"},
		"guest": {scope, "this machine: make, pid 50, in a command of fork exec"},
	} {
		e, u := clitest.Env(), &effecttest.Units{}
		m := e.Machine.(*effecttest.Machine)
		m.Dirs["/var/lib/ws"] = 0o755
		m.Files[bootIDFile] = []byte("one\n")
		procsOf(m, c.cgroup)
		e.Euid = 0
		cmd := newGuestUpgradesCmd(e, u)
		if side == "host" {
			cmd = newHostUpgradesCmd(e, u, filepath.Join(t.TempDir(), "none.sock"))
		}
		status, out, errs := clitest.Run(e, []*cobra.Command{cmd}, "", "upgrades", "run")
		if want := "the upgrade waits: " + c.held + "\n"; status != 0 || out != want || errs != "" {
			t.Errorf("the %s: status %d, out %q, errs %q; want 0 and %q", side, status, out, errs, want)
		}
		w, err := base.ParseWaits(m.Files[base.WaitsFile])
		if err != nil || w.Upgrade.Why != c.held || len(u.Calls) != 0 || slices.Contains(m.Calls, "run systemctl reboot") {
			t.Errorf("the %s: kept %+v, %v, systemd's calls %q, calls %q; want the work kept and nothing started", side, w, err, u.Calls, m.Calls)
		}
	}
}

func TestUpgradesRefusesAnyoneButRoot(t *testing.T) {
	t.Parallel()
	e, u := clitest.Env(), &effecttest.Units{}
	e.Euid = 1000
	status, _, errs := clitest.Run(e, []*cobra.Command{newGuestUpgradesCmd(e, u)}, "", "upgrades", "run")
	if status != 1 || errs != "ws upgrades run: run it as root\n" || len(u.Calls) != 0 {
		t.Errorf("status %d, errs %q, calls %q; want 1 and a refusal", status, errs, u.Calls)
	}
}

// The check fails on a wait of three nights, on the host or in a guest, and names each younger one. A
// guest that gives no answer is left to the check of the guests.
func TestUpgradesCheckReadsTheHostAndItsGuests(t *testing.T) {
	t.Parallel()
	const (
		one    = `{"upgrade":{"nights":1,"last":"2026-12-20T06:15:00Z","why":"main: claude, pid 7"}}`
		three  = `{"upgrade":{"nights":3,"last":"2026-12-20T06:15:00Z","why":"this machine: make, pid 9"}}`
		read   = "incus exec lab -- sh -c test ! -e \"$1\" || cat \"$1\" sh "
		exec   = read + base.WaitsFile
		listOf = read + docker.StoppedFile
	)
	pass := "upgrades: none has waited three nights\n"
	for _, c := range []struct {
		name, host string
		guest      effecttest.Result
		status     int
		out        string
	}{
		{"nothing waits", "", effecttest.Result{}, 0, pass},
		{"the host's first night", one, effecttest.Result{}, 0, "this host: an upgrade has waited 1 night: main: claude, pid 7\n" + pass},
		{"the guest's third night", "", effecttest.Result{Out: []byte(three)}, 1, "the guest lab: an upgrade has waited 3 nights: this machine: make, pid 9\n"},
		{"the host's third night", three, effecttest.Result{}, 1, "this host: an upgrade has waited 3 nights: this machine: make, pid 9\n"},
		{"a guest that is down", "", effecttest.Result{Err: effecttest.ExitError(1)}, 0, "the guest lab: no read of its nights: "},
	} {
		m := effecttest.NewMachine()
		m.Files[hostVars], m.Files[bootIDFile] = []byte(guestsFile), []byte("one\n")
		if c.host != "" {
			m.Files[base.WaitsFile] = []byte(c.host)
		}
		m.Results[exec], m.Results[listOf] = c.guest, effecttest.Result{}
		p := fakeProcess()
		p.Machine, p.Euid = m, 0
		status, out, errs := runWs(p, "", "ubuntu", "host", "upgrades", "check")
		if status != c.status || !strings.HasPrefix(out, c.out) || errs != "" {
			t.Errorf("%s: status %d, out %q, errs %q; want %d and %q", c.name, status, out, errs, c.status, c.out)
		}
	}
}

// A host whose switch is off says so in a note. No night's run ends a wait there, so one of three
// nights, the host's or a guest's, is a note too. A container left down still fails.
func TestUpgradesCheckWithTheSwitchOffFailsNoWait(t *testing.T) {
	t.Parallel()
	const (
		three = `{"upgrade":{"nights":3,"last":"2026-12-20T04:15:00Z","why":"this machine: make, pid 9"}}`
		read  = "incus exec lab -- sh -c test ! -e \"$1\" || cat \"$1\" sh "
		notes = "WS_NIGHTLY_UPGRADES_ENABLED is false: a setup turns the night's upgrades off on this host and in its guests\n" +
			"this host: an upgrade has waited 3 nights: this machine: make, pid 9\n" +
			"the guest lab: an upgrade has waited 3 nights: this machine: make, pid 9\n"
	)
	for name, c := range map[string]struct {
		stopped string
		status  int
		out     string
	}{
		"waits alone":           {"", 0, notes + "upgrades: none has waited three nights\n"},
		"a container left down": {"aaa store left-down\n", 1, notes + "this host: Docker's upgrade left down store: "},
	} {
		m := effecttest.NewMachine()
		m.Files[hostVars], m.Files[bootIDFile] = []byte(guestsFile+"WS_NIGHTLY_UPGRADES_ENABLED: false\n"), []byte("one\n")
		m.Files[base.WaitsFile], m.Files[docker.StoppedFile] = []byte(three), []byte(c.stopped)
		m.Results[read+base.WaitsFile], m.Results[read+docker.StoppedFile] = effecttest.Result{Out: []byte(three)}, effecttest.Result{}
		p := fakeProcess()
		p.Machine, p.Euid = m, 0
		status, out, errs := runWs(p, "", "ubuntu", "host", "upgrades", "check")
		if status != c.status || !strings.HasPrefix(out, c.out) || (c.status == 0 && (out != c.out || errs != "")) {
			t.Errorf("%s: status %d, out %q, errs %q; want %d and %q", name, status, out, errs, c.status, c.out)
		}
	}
}

// A container that did not start after Docker's upgrade fails the check until it does, as nothing else
// reports it. One that an upgrade stopped a moment ago is no fault.
func TestUpgradesCheckNamesAContainerLeftDown(t *testing.T) {
	t.Parallel()
	const read = "incus exec lab -- sh -c test ! -e \"$1\" || cat \"$1\" sh "
	m := effecttest.NewMachine()
	m.Files[hostVars], m.Files[bootIDFile] = []byte(guestsFile), []byte("one\n")
	m.Files[docker.StoppedFile] = []byte("aaa store left-down\nbbb web\n")
	m.Results[read+base.WaitsFile] = effecttest.Result{}
	m.Results[read+docker.StoppedFile] = effecttest.Result{Out: []byte("ccc cache left-down\n")}
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	status, out, _ := runWs(p, "", "ubuntu", "host", "upgrades", "check")
	want := "this host: Docker's upgrade left down store: run ws ubuntu host docker upgrade after there, which starts each or says why\n" +
		"the guest lab: Docker's upgrade left down cache: run ws ubuntu guest docker upgrade after there, which starts each or says why\n"
	if status != 1 || out != want {
		t.Errorf("status %d, out %q; want 1 and %q", status, out, want)
	}
}
