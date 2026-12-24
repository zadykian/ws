package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/base"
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
