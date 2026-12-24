package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// valuesFile is the host's values, whose WS_FORKS the idle cases change and put back.
const valuesFile = "/etc/ws/values.yml"

// idleStep is how often a poll of the idle cases runs its probe, as the idle watch is slow.
const idleStep = 5 * time.Second

const (
	// idleSpan and keepSpan are the idle and the keep that idleValues gives WS_FORKS.
	idleSpan = 40 * time.Second
	keepSpan = 40 * time.Second
	// idleSweep is how often the service sweeps at that idle: a quarter of it.
	idleSweep = idleSpan / 4
)

// idleValues is the line of WS_FORKS that the idle cases write, made from the spans that the
// waits read.
var idleValues = fmt.Sprintf("idle: %ds, keep: %ds", idleSpan/time.Second, keepSpan/time.Second)

// forkIdle holds the cases of the idle sweep, of start and stop, and of the host's ws in a fork.
// main's forks run with WS_FORKS idle and keep at 40 seconds. Check 27 runs inside its waits.
func forkIdle(t *testing.T) {
	saved := t.TempDir() + "/values.yml"
	e2e.Fatal(t, e2e.Run(t.Context(), "cp", valuesFile, saved).Exits(0))
	// restore puts the values back, and the service reads them.
	restore := func(ctx context.Context) error {
		if err := e2e.Run(ctx, "cp", saved, valuesFile).Exits(0); err != nil {
			return err
		}
		return hostForks(ctx, "reload").Exits(0)
	}
	e2e.Cleanup(t, 4*(boot+5*time.Minute), func(ctx context.Context) {
		drop(ctx, "i1", "i2", "i3", "i4")
		_ = restore(ctx)
	})
	poll := func(bound time.Duration, probe func(context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error { return e2e.Poll(ctx, bound, idleStep, probe) }
	}

	e2e.Must(t, "main holds a repository with a tracked file", ran(inMain("sh", "-c",
		"mkdir -p /root/guard && cd /root/guard && git init -q && echo a >tracked && git add tracked && git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m one")...))
	// The two names keep the shell's text, a minute, as the proof compares them with its run.
	e2e.Must(t, "WS_FORKS idle and keep turn to a minute", ran("sed", "-i", "s/idle: 30m, keep: 1d/"+idleValues+"/", valuesFile))
	e2e.Check(t, "the values hold a minute", ran("grep", "-q", idleValues, valuesFile))
	e2e.Must(t, "the service reads them", ran(ws, "ubuntu", "host", "forks", "reload"))
	e2e.Check(t, "the service holds them", ran(ws, "ubuntu", "host", "forks", "reload", "--check"))
	session := sessionKept(t)

	i1 := madeIn(t, "i1", "true")
	i2 := madeIn(t, "i2", "sh", "-c", "echo z >>tracked")
	i3 := madeIn(t, "i3", "sh", "-c", "setsid sleep 600 </dev/null >/dev/null 2>&1 & echo ok")
	made3 := time.Now()
	e2e.Must(t, "main lists the three forks", func(context.Context) error {
		if i1 == "" || i2 == "" || i3 == "" {
			return fmt.Errorf("got the forks %q, %q and %q, want three names", i1, i2, i3)
		}
		return nil
	})
	e2e.Check(t, "the clean idle fork goes within 3 minutes", poll(3*time.Minute, absent(i1)))
	e2e.Check(t, "the idle fork with work stops within 3 minutes", poll(3*time.Minute, stateIs(i2, "STOPPED")))
	e2e.Must(t, "fork remove refuses it, with exit 3", offTerminal(3, "remove", i2))
	// The detached process's scope keeps i3 up past an idle and two sweeps. The sweep that found it
	// past its idle has run by then, and i2's stop showed that it acts.
	pause(t.Context(), made3.Add(idleSpan+2*idleSweep))
	e2e.Check(t, "the fork with a detached process still runs", stateIs(i3, "RUNNING"))
	// It stops the cases where it fails: the host's night run would then upgrade and reboot the runner.
	e2e.Must(t, "the host names the detached process and its fork", hostNames(i3+": sleep, pid [0-9]+, in a command of fork exec"))
	upgradeWaits(t, i3)

	e2e.Must(t, "i3's ws turns to another", ran("incus", "exec", i3, "--", "cp", "/bin/true", ws))
	e2e.Must(t, "a reload pushes the host's ws into the running fork", ran(ws, "ubuntu", "host", "forks", "reload"))
	e2e.Check(t, "i3 holds the host's ws again within a minute", poll(time.Minute, sameWS(i3)))
	e2e.Must(t, "fork stop off a terminal refuses i3, with exit 4", offTerminal(4, "stop", i3))
	e2e.Must(t, "fork stop --force stops it", ran(inMain(ws, "ubuntu", "guest", "fork", "stop", "--force", i3)...))
	e2e.Check(t, "i3 is stopped", stateIs(i3, "STOPPED"))
	stopped3 := time.Now()

	// i2's work runs inside the wait for i3's keep.
	e2e.Must(t, "stopped i2's ws turns to another", ran("incus", "file", "push", "/bin/true", i2+ws))
	e2e.Must(t, "fork start starts i2", booting(inMain(ws, "ubuntu", "guest", "fork", "start", i2)...))
	e2e.Check(t, "i2 holds the host's ws after its start", sameWS(i2))
	e2e.Must(t, "fork stop stops i2, where nothing runs", ran(inMain(ws, "ubuntu", "guest", "fork", "stop", i2)...))
	e2e.Check(t, "i2 is stopped", stateIs(i2, "STOPPED"))

	// The prune runs 10 seconds past i3's keep, which counts from the stamp of its stop, as the
	// shell's 70 seconds did at a keep of a minute.
	pause(t.Context(), stopped3.Add(keepSpan+10*time.Second))
	e2e.Must(t, "the prune runs past keep", ran(ws, "ubuntu", "host", "forks", "prune"))
	e2e.Check(t, "the prune removed i3, clean past keep", absent(i3))
	e2e.Check(t, "the prune kept i2, which holds work", stateIs(i2, "STOPPED"))
	session.reentered(t)

	e2e.Must(t, "WS_FORKS goes back", restore)
	i4 := madeIn(t, "i4", "true")
	e2e.Check(t, "i4 runs beside stopped i2", stateIs(i4, "RUNNING"))
	upgradeRuns(t, i4)
	// A fork's profile alone keeps it out of these, so the Go tests of Strays try the parent's key.
	e2e.Check(t, "the plan exits 0 and warns of no fork", planClean)
	e2e.Check(t, "guests list shows no stopped fork", guestsLack(i2))
	e2e.Check(t, "guests list shows no running fork", guestsLack(i4))
	acrossUpdate(t)
}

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

// upgradeRuns checks that the night's run upgrades an idle fork. A fork never reboots, so the runner
// stays up. The upgrade may re-exec the fork's systemd, which cuts root's systemctl off its job. The
// unit runs on, so the case waits for its end and reads its result.
func upgradeRuns(t *testing.T, fork string) {
	t.Helper()
	e2e.Must(t, "the idle fork's night run starts", ran(inAt(fork, "systemctl", "start", "--no-block", "ws-upgrade.service")...))
	e2e.Check(t, "the idle fork's night run upgrades it", func(ctx context.Context) error {
		err := upgraded(ctx, fork)
		if err != nil {
			showUpgrade(ctx, fork)
		}
		return err
	})
}

// upgraded waits for the end of the fork's first night run, before which its unit has no such time. It
// holds where the unit succeeded and ws's state has no upgrade that waits.
func upgraded(ctx context.Context, fork string) error {
	show := func(property string) []string {
		return inAt(fork, "systemctl", "show", "-P", property, "ws-upgrade.service")
	}
	if err := e2e.Poll(ctx, aptBound, idleStep, holds(regexp.MustCompile(`^[1-9]`), show("InactiveEnterTimestampMonotonic")...)); err != nil {
		return err
	}
	if err := prints(ctx, "success", show("Result")...); err != nil {
		return err
	}
	return holds(regexp.MustCompile(`^\{"upgrade":\{"nights":0,"why":""\}`), inAt(fork, "cat", "/var/lib/ws/upgrades.json")...)(ctx)
}

// showUpgrade prints what the fork keeps of its night run: the journals, the log of
// unattended-upgrades and ws's state. systemd's own journal names each re-exec.
func showUpgrade(ctx context.Context, fork string) {
	journal := []string{"journalctl", "--no-pager", "-q", "-o", "short-precise", "-n", "200"}
	for _, args := range [][]string{
		append(slices.Clone(journal), "-u", "ws-upgrade.service", "-u", "apt-daily.service", "-u", "apt-daily-upgrade.service"),
		append(slices.Clone(journal), "_PID=1"),
		{"tail", "-n", "100", "/var/log/unattended-upgrades/unattended-upgrades.log"},
		{"cat", "/var/lib/ws/upgrades.json"},
	} {
		fmt.Println(strings.Join(args, " "))
		_ = loud(ctx, e2e.Bound, inAt(fork, args...)...)
	}
}

// pause waits until at, or until the test ends.
func pause(ctx context.Context, at time.Time) {
	select {
	case <-ctx.Done():
	case <-time.After(time.Until(at)):
	}
}

// stateIs is a case that holds where the instance's state is want, RUNNING or STOPPED.
func stateIs(name, want string) func(context.Context) error {
	return printing(want, "incus", "list", "^"+name+"$", "--format", "csv", "--columns", "s")
}

// absent is a case that holds where Incus holds no instance of the name.
func absent(name string) func(context.Context) error {
	return printing("", "incus", "list", "^"+name+"$", "--format", "csv", "--columns", "s")
}

// madeIn makes main's fork of the label for /root/guard, runs the rest there, and gives its name.
// Its failure stops the scripted case, as the shell's assignment of it did.
func madeIn(t *testing.T, label string, args ...string) string {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, booted(ctx, inMain(append([]string{"/usr/local/bin/fork", "--label", label, "--dir", "/root/guard", "--"}, args...)...)...).Exits(0))
	name, err := labelled(ctx, label)
	e2e.Fatal(t, err)
	return name
}

// offTerminal is a case that runs ws's fork command in main off a terminal, and wants the exit code.
func offTerminal(code int, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		return e2e.Run(ctx, append([]string{"incus", "exec", "-T", "main", "--", ws, "ubuntu", "guest", "fork"}, args...)...).Exits(code)
	}
}

// planClean holds where the host's plan exits 0 and names no fork a stray.
func planClean(ctx context.Context) error {
	r := e2e.Run(ctx, ws, "ubuntu", "host", "setup", "--in-place", "--plan")
	if err := r.Exits(0); err != nil {
		return err
	}
	if strings.Contains(r.Stdout+r.Stderr, "is not in WS_INCUS_GUESTS") {
		return errors.New("the plan names a fork a stray, as it is not in WS_INCUS_GUESTS")
	}
	return nil
}

// guestsLack is a case that holds where guests list runs and names no fork of the name.
func guestsLack(name string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, ws, "ubuntu", "host", "guests", "list")
		if err := r.Exits(0); err != nil {
			return err
		}
		if line := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `\b.*$`).FindString(r.Stdout); line != "" {
			return fmt.Errorf("got the line %q of guests list, want none of %s", line, name)
		}
		return nil
	}
}

// sameWS is a case that holds where the fork holds the host's ws, by their SHA-256.
func sameWS(fork string) func(context.Context) error {
	return func(ctx context.Context) error {
		host, err := text(ctx, "sha256sum", ws)
		if err != nil {
			return err
		}
		held, err := text(ctx, "incus", "exec", fork, "--", "sha256sum", ws)
		if err != nil {
			return err
		}
		host, _, _ = strings.Cut(host, " ")
		held, _, _ = strings.Cut(held, " ")
		if err := e2e.Equal(held, host); err != nil {
			return fmt.Errorf("the SHA-256 of %s's ws: %w", fork, err)
		}
		return nil
	}
}
