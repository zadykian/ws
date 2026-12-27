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

const (
	// nightRepo is the repository in main where the night's fork starts and leaves a file. The file is
	// work, so the idle sweep stops the fork and does not remove it.
	nightRepo = "/root/w96"
	// nightIdle sets WS_FORKS idle to 40 seconds, which the upgrade outlasts.
	nightIdle = "s/idle: 30m/idle: 40s/"
	// nightMeets is the shortest run that a sweep past the idle surely meets. The gap that the service
	// began before the reload may take a minute yet, and those after it take 10 seconds.
	nightMeets = time.Minute
	// nightState is ws's state of the night's runs, which a run writes as it ends.
	nightState = "/var/lib/ws/upgrades.json"
)

// forkNight holds the night's run of the upgrade: a sleep that a fork's command left behind puts it
// off, and its end lets the run upgrade the fork. The fork passes its idle amid the upgrade, and the
// idle sweep waits for the upgrade's end. It comes last in its job, as the upgrade takes minutes and
// no case needs what it leaves.
func forkNight(t *testing.T) {
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) { e2e.Run(ctx, inMain("rm", "-rf", nightRepo)...) })
	dropping(t, "n1")
	ctx := t.Context()
	e2e.Must(t, "main holds a repository for the night's fork", ran(inMain("sh", "-c", "mkdir -p "+nightRepo+" && cd "+nightRepo+
		" && git init -q && git -c user.name=ci -c user.email=ci@ci.invalid commit -q --allow-empty -m one")...))
	e2e.Must(t, "a command of a new fork leaves a file and a sleep behind", booting(inMain("/usr/local/bin/fork", "--label", "n1",
		"--dir", nightRepo, "--", "sh", "-c", "echo a >one; setsid sleep 600 </dev/null >/dev/null 2>&1 & echo ok")...))
	fork, err := labelled(ctx, "n1")
	e2e.Fatal(t, err)
	// It stops the cases where it fails: the host's night run would then upgrade and reboot the runner.
	e2e.Must(t, "the host names the detached process and its fork", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, checkStep, hostNames(fork+": sleep, pid [0-9]+, in a command of fork exec"))
	})
	upgradeWaits(t, fork)
	trialValues(t, nightIdle)
	e2e.Must(t, "the values hold an idle of 40 seconds", ran("grep", "-q", "idle: 40s", valuesFile))
	e2e.Must(t, "the service reads it", ran(ws, "ubuntu", "host", "forks", "reload"))
	// A command of the service starts the fork's idle again, so the run has 40 seconds to begin.
	e2e.Must(t, "the fork's sleep ends", func(ctx context.Context) error {
		return guestFork(ctx, "exec", fork, "--", "pkill", "-x", "sleep").Exits(0)
	})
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
		regexp.MustCompile(`"why":"this machine: `+sleeps), inAt(fork, "cat", nightState)...))
	for _, in := range [][]string{nil, inAt(fork)} {
		e2e.Check(t, "neither run starts apt", printing("0", append(slices.Clone(in),
			"systemctl", "show", "-P", "InactiveExitTimestampMonotonic", "apt-daily.service")...))
	}
}

// upgradeRuns checks that the night's run upgrades the fork, now idle, and that the sweep waits for its
// end. The upgrade may re-exec the fork's systemd, which cuts root's systemctl off its job, so the case
// starts the unit alone. A fork never reboots, so the runner stays up.
func upgradeRuns(t *testing.T, fork string) {
	t.Helper()
	ctx := t.Context()
	held, err := text(ctx, packages(fork)...)
	e2e.Fatal(t, err)
	began := time.Now()
	e2e.Must(t, "the idle fork's night run starts", ran(inAt(fork, "systemctl", "start", "--no-block", "ws-upgrade.service")...))
	e2e.Must(t, "the idle sweep stops the fork", func(ctx context.Context) error {
		return showing(ctx, fork, e2e.Poll(ctx, aptBound, checkStep, stateIs(fork, "STOPPED")))
	})
	stopped := time.Since(began)
	e2e.Must(t, "the stopped fork starts again", booting(inMain(ws, "ubuntu", "guest", "fork", "start", fork)...))
	e2e.Must(t, "the fork's night run upgraded it before the stop", func(ctx context.Context) error {
		return showing(ctx, fork, holds(regexp.MustCompile(`^\{"upgrade":\{"nights":0,"why":""\}`),
			inAt(fork, "cat", nightState)...)(ctx))
	})
	ended, err := modified(ctx, fork, nightState)
	e2e.Fatal(t, err)
	took := ended.Sub(began)
	if took < nightMeets {
		e2e.Warn(t, fmt.Sprintf("the night's run took %.0f seconds, under %.0f, so the idle sweep may not have met it",
			took.Seconds(), nightMeets.Seconds()))
	}
	now, err := text(ctx, packages(fork)...)
	e2e.Error(t, err)
	log, err := text(ctx, inAt(fork, "cat", upgradesLog)...)
	e2e.Error(t, err)
	brought := newLines(held, now)
	t.Logf("the night's run took %.0f seconds, and the idle sweep stopped the fork after %.0f. It brought %d packages: %s\n%s",
		took.Seconds(), stopped.Seconds(), len(brought), strings.Join(brought, ", "), log)
}

// modified gives the time, to the second, at which the file of the fork was last written.
func modified(ctx context.Context, fork, file string) (time.Time, error) {
	out, err := text(ctx, inAt(fork, "stat", "-c", "%Y", file)...)
	if err != nil {
		return time.Time{}, err
	}
	at, err := strconv.ParseInt(out, 10, 64)
	return time.Unix(at, 0), err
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

// showing returns err. Where there is one, it first prints what the fork keeps of its night run.
func showing(ctx context.Context, fork string, err error) error {
	if err != nil {
		showUpgrade(ctx, fork)
	}
	return err
}

// showUpgrade prints what the fork keeps of its night run: the journals, the log of
// unattended-upgrades and ws's state. systemd's own journal names each re-exec.
func showUpgrade(ctx context.Context, fork string) {
	journal := []string{"journalctl", "--no-pager", "-q", "-o", "short-precise", "-n", "200"}
	for _, args := range [][]string{
		append(slices.Clone(journal), "-u", "ws-upgrade.service", "-u", "apt-daily.service", "-u", "apt-daily-upgrade.service"),
		append(slices.Clone(journal), "_PID=1"),
		{"tail", "-n", "100", upgradesLog},
		{"cat", nightState},
	} {
		fmt.Println(strings.Join(args, " "))
		_ = loud(ctx, e2e.Bound, inAt(fork, args...)...)
	}
}
