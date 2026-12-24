package host

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkNight holds the night's run of the upgrade: a sleep that a fork's command left behind puts it
// off, and its end lets the run upgrade the fork. It comes last in its job, as the upgrade takes
// minutes and no case needs what it leaves.
func forkNight(t *testing.T) {
	dropping(t, "n1")
	ctx := t.Context()
	e2e.Must(t, "a command of a new fork leaves a sleep behind", booting(inMain("/usr/local/bin/fork", "--label", "n1", "--",
		"sh", "-c", "setsid sleep 600 </dev/null >/dev/null 2>&1 & echo ok")...))
	fork, err := labelled(ctx, "n1")
	e2e.Fatal(t, err)
	// It stops the cases where it fails: the host's night run would then upgrade and reboot the runner.
	e2e.Must(t, "the host names the detached process and its fork", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, checkStep, hostNames(fork+": sleep, pid [0-9]+, in a command of fork exec"))
	})
	upgradeWaits(t, fork)
	e2e.Must(t, "the fork's sleep ends", ran(inAt(fork, "pkill", "-x", "sleep")...))
	e2e.Must(t, "no work runs in the fork", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, checkStep, printing("no work runs", inAt(fork, ws, "ubuntu", "guest", "work")...))
	})
	upgradeRuns(t, fork)
}

// upgradesLog is unattended-upgrades' own log. Its times part the download from the upgrade.
const upgradesLog = "/var/log/unattended-upgrades/unattended-upgrades.log"

// nightRun is the arguments that start a run of the night's upgrade.
var nightRun = []string{"systemctl", "start", "ws-upgrade.service"}

// upgradeWaits checks that the sleep of the fork, which no session holds, puts off the night's run of
// the host and of the fork itself.
func upgradeWaits(t *testing.T, fork string) {
	t.Helper()
	const sleeps = `sleep, pid [0-9]+, in a command of fork exec`
	e2e.Must(t, "the host's night run passes with the fork at work", ran(nightRun...))
	e2e.Check(t, "the host's upgrade waits for the fork", holds(
		regexp.MustCompile(`^this host: an upgrade has waited 1 night: .*`+regexp.QuoteMeta(fork)+`: `+sleeps),
		ws, "ubuntu", "host", "upgrades", "check"))
	e2e.Must(t, "the fork's night run passes at work", ran(inAt(fork, nightRun...)...))
	e2e.Check(t, "the fork's upgrade waits for its sleep", holds(
		regexp.MustCompile(`"why":"this machine: `+sleeps), inAt(fork, "cat", "/var/lib/ws/upgrades.json")...))
	for _, in := range [][]string{nil, inAt(fork)} {
		e2e.Check(t, "neither run starts apt", printing("0", append(slices.Clone(in),
			"systemctl", "show", "-P", "InactiveExitTimestampMonotonic", "apt-daily.service")...))
	}
}

// upgradeRuns checks that the night's run upgrades the fork, now idle. A fork never reboots, so the
// runner stays up. The upgrade may re-exec the fork's systemd, which cuts root's systemctl off its
// job. The unit runs on, so the case waits for its end and reads its result. It then prints what the
// upgrade cost, in the group of the fork cases.
func upgradeRuns(t *testing.T, fork string) {
	t.Helper()
	ctx := t.Context()
	before, err := nightEnd(ctx, fork)
	e2e.Fatal(t, err)
	held, err := text(ctx, packages(fork)...)
	e2e.Fatal(t, err)
	began := time.Now()
	e2e.Must(t, "the idle fork's night run starts", ran(inAt(fork, "systemctl", "start", "--no-block", "ws-upgrade.service")...))
	e2e.Check(t, "the idle fork's night run upgrades it", func(ctx context.Context) error {
		err := upgraded(ctx, fork, before)
		if err != nil {
			showUpgrade(ctx, fork)
		}
		return err
	})
	took := time.Since(began)
	now, err := text(ctx, packages(fork)...)
	e2e.Error(t, err)
	log, err := text(ctx, inAt(fork, "cat", upgradesLog)...)
	e2e.Error(t, err)
	brought := newLines(held, now)
	t.Logf("the night's run took %.0f seconds and brought %d packages: %s\n%s",
		took.Seconds(), len(brought), strings.Join(brought, ", "), log)
}

// packages gives the arguments that print each package of the fork with its version, a line each.
func packages(fork string) []string {
	return inAt(fork, "dpkg-query", "-W", "-f", "${binary:Package} ${Version}\\n")
}

// newLines gives the lines of after that before lacks: the packages that an upgrade brought.
func newLines(before, after string) []string {
	held := map[string]bool{}
	for line := range strings.Lines(before) {
		held[strings.TrimSpace(line)] = true
	}
	var brought []string
	for line := range strings.Lines(after) {
		if line = strings.TrimSpace(line); !held[line] {
			brought = append(brought, line)
		}
	}
	return brought
}

func TestNewLines(t *testing.T) {
	t.Parallel()
	got := newLines("bash 5.3-1\nlibc6:amd64 2.43-1\nzip 3.0-15", "bash 5.3-1\nlibc6:amd64 2.43-2\nlibnew 1.0\nzip 3.0-15")
	if want := []string{"libc6:amd64 2.43-2", "libnew 1.0"}; !slices.Equal(got, want) {
		t.Errorf("got the packages %q, want %q", got, want)
	}
}

// upgraded waits for the fork's night run to end past the end before. It holds where the unit
// succeeded and ws's state has no upgrade that waits.
func upgraded(ctx context.Context, fork string, before int64) error {
	if err := e2e.Poll(ctx, aptBound, checkStep, func(ctx context.Context) error {
		ended, err := nightEnd(ctx, fork)
		if err == nil && ended <= before {
			err = fmt.Errorf("the night's run of %s goes on", fork)
		}
		return err
	}); err != nil {
		return err
	}
	if err := prints(ctx, "success", nightUnit(fork, "Result")...); err != nil {
		return err
	}
	return holds(regexp.MustCompile(`^\{"upgrade":\{"nights":0,"why":""\}`), inAt(fork, "cat", "/var/lib/ws/upgrades.json")...)(ctx)
}

// nightEnd gives when the fork's last night run ended, in microseconds of its clock since the boot.
func nightEnd(ctx context.Context, fork string) (int64, error) {
	got, err := text(ctx, nightUnit(fork, "InactiveEnterTimestampMonotonic")...)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(got, 10, 64)
}

// nightUnit gives the arguments that print a property of the fork's unit of the night's run.
func nightUnit(fork, property string) []string {
	return inAt(fork, "systemctl", "show", "-P", property, "ws-upgrade.service")
}

// showUpgrade prints what the fork keeps of its night run: the journals, the log of
// unattended-upgrades and ws's state. systemd's own journal names each re-exec.
func showUpgrade(ctx context.Context, fork string) {
	journal := []string{"journalctl", "--no-pager", "-q", "-o", "short-precise", "-n", "200"}
	for _, args := range [][]string{
		append(slices.Clone(journal), "-u", "ws-upgrade.service", "-u", "apt-daily.service", "-u", "apt-daily-upgrade.service"),
		append(slices.Clone(journal), "_PID=1"),
		{"tail", "-n", "100", upgradesLog},
		{"cat", "/var/lib/ws/upgrades.json"},
	} {
		fmt.Println(strings.Join(args, " "))
		_ = loud(ctx, e2e.Bound, inAt(fork, args...)...)
	}
}
