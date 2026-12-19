package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// setupBound bounds a setup, within each step's -test.timeout. The first takes 8 to 13.5 minutes.
	setupBound = 17 * time.Minute
	// planBound bounds a plan, which holds each guest's. One took 15 seconds in that run.
	planBound = 5 * time.Minute
)

// setup runs ws's setup of the host on the tree in place, as on a new machine, as the checkout is
// no tag for setup to fetch. Its output shows as it runs, and its Result keeps it.
func setup(ctx context.Context, bound time.Duration, args ...string) (e2e.Result, error) {
	if info, err := os.Stat(ws); err != nil || info.Mode()&0o111 == 0 {
		return e2e.Result{}, errors.New("/usr/local/bin/ws is missing: .tools/install-build installs it")
	}
	cmd := e2e.Cmd{Args: append([]string{ws, "ubuntu", "host", "setup", "--in-place"}, args...),
		Bound: bound, Show: os.Stdout}
	return cmd.Run(ctx), nil
}

// applies is a case whose setup exits 0 and prints no warning.
func applies(ctx context.Context) error {
	r, err := setup(ctx, setupBound)
	if err != nil {
		return err
	}
	return r.Clean(0)
}

// plan is a case whose plan exits code and prints no warning. The host's plan holds each guest's,
// so a plan of 0 holds main's too.
func plan(code int) func(context.Context) error {
	return func(ctx context.Context) error {
		r, err := setup(ctx, planBound, "--plan")
		if err != nil {
			return err
		}
		return r.Clean(code)
	}
}

// firstSetup runs the first setup and its plans.
func (r *runner) firstSetup(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the plan before the first run has changes to make", plan(2))
	e2e.Must(t, "the first setup runs", r.first)
	e2e.Check(t, "no upgrade ran, and no apt command waited for dpkg's lock", func(ctx context.Context) error {
		return aptQuiet(ctx, r.log, r.since)
	})
	e2e.Check(t, "the first setup leaves nothing to do", plan(0))
}

// first runs the first setup, and keeps its output and its start for the cases that read them.
// Where it fails, its error holds aptQuiet's too: whether an upgrade held dpkg's lock under it.
func (r *runner) first(ctx context.Context) error {
	r.since = time.Now()
	res, err := setup(ctx, setupBound)
	if err != nil {
		return err
	}
	r.log = res.Stdout
	if err := res.Clean(0); err != nil {
		return errors.Join(err, aptQuiet(ctx, r.log, r.since))
	}
	return nil
}

// aptQuiet holds where no apt command of the log waited for dpkg's lock, and neither of apt's daily
// services ran. The image keeps them off, so a run is the bootstrap's. It prints systemd's reloads
// since the start, and a service's start among them.
func aptQuiet(ctx context.Context, log string, since time.Time) error {
	_ = aptState(ctx)
	journal := e2e.Run(ctx, "journalctl", "--no-pager", "-o", "short-iso-precise", "--since",
		fmt.Sprintf("@%d", since.Unix()), "_PID=1")
	for line := range strings.Lines(journal.Stdout) {
		if strings.Contains(line, "Reloading finished") || strings.Contains(line, "apt-daily") {
			fmt.Print(line)
		}
	}
	var errs []error
	var waits []string
	for line := range strings.Lines(log) {
		if len(waits) < 5 && (strings.Contains(line, "Waiting for cache lock") || strings.Contains(line, "Could not get lock")) {
			waits = append(waits, strings.TrimSuffix(line, "\n"))
		}
	}
	if len(waits) > 0 {
		errs = append(errs, fmt.Errorf("an apt command waited for dpkg's lock:\n%s", strings.Join(waits, "\n")))
	}
	for _, unit := range []string{"apt-daily.service", "apt-daily-upgrade.service"} {
		exited, err := text(ctx, "systemctl", "show", "-P", "InactiveExitTimestampMonotonic", unit)
		if err == nil && exited != "0" {
			err = fmt.Errorf("%s ran: got InactiveExitTimestampMonotonic %s, want 0", unit, exited)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// handEdit makes main's claude settings due: days of 7 and a dropped choice. A guest's plan sees
// mise's merge by mise's status alone (internal/claudecfg/README.md).
const handEdit = `f=/root/.claude/settings.json
    edited=$(jq ".cleanupPeriodDays = 7 | del(.theme)" "$f") && printf "%s\n" "$edited" >"$f"`

// secondSetup runs the second setup, and main's setup again by force, on claude's settings edited
// by hand. Each must leave a plan of 0.
func secondSetup(t *testing.T) {
	t.Helper()
	e2e.Must(t, "the second setup runs", applies)
	e2e.Check(t, "the second setup leaves nothing to do", plan(0))
	e2e.Check(t, "the verify's mise reads the units' names alone", namesAlone)
	e2e.Must(t, "main's claude settings take a hand's edit", ran(inMain("sh", "-ec", handEdit)...))
	e2e.Check(t, "the plan sees main's changed claude settings", plan(2))
	e2e.Must(t, "the guest's forced setup runs", func(ctx context.Context) error {
		cmd := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "guests", "setup", "main"},
			Bound: setupBound, Show: os.Stdout}
		return cmd.Run(ctx).Clean(0)
	})
	e2e.Check(t, "the guest's forced setup leaves nothing to do", plan(0))
}

// miseStatus is what mise bootstrap packages status --json prints, by backend.
type miseStatus map[string]struct {
	Packages []struct {
		Package          string `json:"package"`
		InstalledVersion string `json:"installed_version"`
	} `json:"packages"`
}

// namesAlone holds where the units of ws's packages read as unread, with WS_UNIT_NAMES_ONLY set, as
// the verify reads them.
func namesAlone(ctx context.Context) error {
	out, err := text(ctx, "env", "WS_UNIT_NAMES_ONLY=1", "mise", "-C", "/opt/ws/ubuntu/host",
		"bootstrap", "packages", "status", "--json")
	if err != nil {
		return err
	}
	var status miseStatus
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		return fmt.Errorf("mise's status: %w", err)
	}
	packages := status["ws"].Packages
	if len(packages) == 0 {
		return errors.New("mise's status lists no package of ws's")
	}
	for _, p := range packages {
		if !strings.HasPrefix(p.InstalledVersion, "unread") {
			return fmt.Errorf("%s: got installed_version %q, want one that starts with unread", p.Package, p.InstalledVersion)
		}
	}
	return nil
}

// priorities checks the weights of the host's own services.
func priorities(t *testing.T) {
	t.Helper()
	e2e.Check(t, "system.slice weighs 1000", fileIs("/sys/fs/cgroup/system.slice/cpu.weight", "1000"))
	weights(t)
	e2e.Check(t, "tailscaled runs at -500", func(ctx context.Context) error {
		pid, err := text(ctx, "systemctl", "show", "-p", "MainPID", "--value", "tailscaled.service")
		if err != nil {
			return err
		}
		return fileIs("/proc/"+pid+"/oom_score_adj", "-500")(ctx)
	})
	e2e.Check(t, "35 each daemon of the host's holds -500", scored)
}
