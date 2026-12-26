package host

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// nextWS is the ws that check 24 updates the host to: a second build of the tree, with another
// SHA-256 than the host's.
var nextWS = flag.String("next-ws", "", "a second build of the tree's ws, which the fork cases' check 24 installs as the host's")

const (
	// marker is the file of check 24's forks that holds each one's label.
	marker = "/root/ws-check-marker"
	// semErr is where the sem run that holds across the update writes its notes, in main.
	semErr = "/root/ws-check-24-sem.err"
	// leaseEnded is the note of a sem run whose lease the service's restart ended.
	leaseEnded = "sem: the fork service ended the lease of ci1"
)

// holding matches main's sem list where main holds ci1.
var holding = regexp.MustCompile(`(?m)^ci1 +1 +main \(since [0-9]+[smhd]\)`)

// update is what check 24's prepare keeps for its verify: main's labels, the host's ws and the
// service's run.
type update struct {
	run, stop, sha, invocation string
}

// acrossUpdate holds check 24 of the real machine's forks, and a sem run held across it. A host's
// ws update reaches the running fork at once, and the stopped one at its start. The update is the
// second build's ws and a setup, which refuses it while work runs, and takes a flag to go ahead.
func acrossUpdate(t *testing.T) {
	const run, stop = "ws-check-24-run", "ws-check-24-stop"
	e2e.Cleanup(t, 2*(boot+5*time.Minute), func(ctx context.Context) {
		endSem(ctx)
		e2e.Run(ctx, inMain("rm", "-f", semErr)...)
		sweep(ctx, "ws-check-24-")
	})
	var u update
	e2e.Must(t, "24 the pair is made", func(ctx context.Context) error {
		u.run, u.stop = run, stop
		for _, label := range []string{run, stop} {
			if err := forkRun(ctx, boot, label, "sh", "-c", `echo "$1" >"$2"`, "sh", label, marker).Exits(0); err != nil {
				return err
			}
		}
		return stopLabel(stop)(ctx)
	})
	e2e.Check(t, "24 the host lists "+run+" running", listedAs(run, "running"))
	e2e.Check(t, "24 the host lists "+stop+" stopped", listedAs(stop, "stopped"))
	e2e.Check(t, "24 the running fork holds the marker", func(ctx context.Context) error {
		name, err := nameOf(ctx, run)
		if err != nil {
			return err
		}
		return prints(ctx, run, "incus", "exec", name, "--", "cat", marker)
	})
	u.sha, _ = hostSHA(t.Context())
	u.invocation, _ = text(t.Context(), "systemctl", "show", "-p", "InvocationID", "--value", "ws-forks.service")
	e2e.Check(t, "24 the running fork holds the host's ws before the update", func(ctx context.Context) error {
		name, err := nameOf(ctx, run)
		if err != nil {
			return err
		}
		return sameWS(name)(ctx)
	})

	holdSem(t)
	e2e.Check(t, "24 the host names main's sem run", hostNames("main: a sem run that holds ci1"))
	fork := holdCommand(t, run)
	e2e.Fatal(t, nextHostWS(t.Context()))
	e2e.Must(t, "24 a setup refuses the new ws, and names the work", func(ctx context.Context) error {
		r, err := setup(ctx, planBound)
		if err != nil {
			return err
		}
		return refusesWork(r, "main: a sem run that holds ci1", fork+": an open command of the fork service")
	})
	e2e.Check(t, "24 the refused setup left the fork service alone", func(ctx context.Context) error {
		now, err := text(ctx, "systemctl", "show", "-p", "InvocationID", "--value", "ws-forks.service")
		if err != nil {
			return err
		}
		return e2e.Equal(now, u.invocation)
	})
	e2e.Must(t, "24 a setup brings the new ws by --cut-work", func(ctx context.Context) error {
		r, err := setup(ctx, setupBound, "--cut-work")
		if err != nil {
			return err
		}
		return r.Clean(0)
	})
	verify(t, u)
	e2e.Check(t, "24 sem run warns once across the update", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, checkStep, func(ctx context.Context) error {
			notes, err := text(ctx, inMain("cat", semErr)...)
			if err != nil {
				return err
			}
			return e2e.Equal(strings.Count(notes, leaseEnded), 1)
		})
	})
	onceWorkEnds(t)
}

// onceWorkEnds has main hold another ws than the host's. The held sem run keeps main's setup from
// replacing it, and its end lets the setup go with no flag.
func onceWorkEnds(t *testing.T) {
	t.Helper()
	mainsSetup := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "guests", "setup", "main"}, Bound: setupBound, Show: os.Stdout}
	// install writes a new file, as the sem run runs the old one.
	e2e.Must(t, "24 main's ws turns to another", ran(inMain("install", "-m", "0755", "/bin/true", ws)...))
	e2e.Must(t, "24 main's setup refuses the host's ws, and names the sem run", func(ctx context.Context) error {
		return refusesWork(mainsSetup.Run(ctx), "main: ws, pid ")
	})
	endSem(t.Context())
	e2e.Must(t, "24 main's setup brings the host's ws once the sem run ends", func(ctx context.Context) error {
		return mainsSetup.Run(ctx).Clean(0)
	})
	e2e.Check(t, "24 main holds the host's ws", sameWS("main"))
}

// endSem ends the sem run that main holds, with its command.
func endSem(ctx context.Context) {
	e2e.Run(ctx, inMain("pkill", "-KILL", "-f", "ws ubuntu guest sem run ci1")...)
	e2e.Run(ctx, inMain("pkill", "-KILL", "-fx", "sleep 600")...)
}

// verify checks the forks of the prepare after the update.
func verify(t *testing.T, u update) {
	t.Helper()
	e2e.Must(t, "24 a prepare ran", func(context.Context) error {
		if u.run == "" || u.stop == "" {
			return errors.New("the prepare kept no labels")
		}
		return nil
	})
	var r, s string
	e2e.Must(t, "24 the host lists both forks", func(ctx context.Context) error {
		var err error
		if r, err = nameOf(ctx, u.run); err != nil {
			return err
		}
		if s, err = nameOf(ctx, u.stop); err != nil {
			return err
		}
		if r == "" || s == "" {
			return fmt.Errorf("run %q, stop %q", r, s)
		}
		return nil
	})
	e2e.Check(t, "24 the host's ws changed since the prepare", func(ctx context.Context) error {
		now, err := hostSHA(ctx)
		return differs(u.sha, now, err)
	})
	e2e.Check(t, "24 ws-forks.service started since the prepare", func(ctx context.Context) error {
		now, err := text(ctx, "systemctl", "show", "-p", "InvocationID", "--value", "ws-forks.service")
		return differs(u.invocation, now, err)
	})
	e2e.Check(t, "24 the running fork "+r+" takes the host's ws", func(ctx context.Context) error {
		return e2e.Poll(ctx, 180*time.Second, checkStep, sameWS(r))
	})
	e2e.Check(t, "24 the stopped fork "+s+" stays stopped", listedAs(u.stop, "stopped"))
	e2e.Must(t, "24 the host starts "+s, func(ctx context.Context) error {
		return booted(ctx, ws, "ubuntu", "host", "forks", "start", s).Exits(0)
	})
}

// hostSHA gives the SHA-256 of the host's ws.
func hostSHA(ctx context.Context) (string, error) {
	sum, err := text(ctx, "sha256sum", ws)
	sum, _, _ = strings.Cut(sum, " ")
	return sum, err
}

// differs holds where the prepare saved a value and the read now, which err failed or not, gives
// another. An empty one, as a failed read leaves, shows no change.
func differs(was, now string, err error) error {
	if err != nil {
		return err
	}
	if was == "" || now == "" || was == now {
		return fmt.Errorf("saved %q, now %q", was, now)
	}
	return nil
}

// holdSem starts a sem run in main that holds ci1 across the update, and waits for main to hold
// it.
func holdSem(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, inMain("sh", "-c", "setsid "+ws+" ubuntu guest sem run ci1 -- sleep 600 </dev/null >/dev/null 2>"+semErr+" &")...).Exits(0))
	e2e.Fatal(t, e2e.Poll(ctx, 30*time.Second, checkStep, func(ctx context.Context) error {
		r := e2e.Run(ctx, inMain(ws, "ubuntu", "guest", "sem", "list")...)
		if err := r.Exits(0); err != nil {
			return err
		}
		if !holding.MatchString(r.Stdout) {
			return fmt.Errorf("got the sem list %q, want main holding ci1", r.Text())
		}
		return nil
	}))
}

// holdCommand starts a command in main's fork of the label by fork exec, waits for the host to name
// it, and gives the fork's name.
func holdCommand(t *testing.T, label string) string {
	t.Helper()
	ctx := t.Context()
	fork, err := nameOf(ctx, label)
	e2e.Fatal(t, err)
	e2e.Fatal(t, e2e.Run(ctx, inMain("sh", "-c", "setsid "+ws+" ubuntu guest fork exec "+fork+" -- sleep 600 </dev/null >/dev/null 2>&1 &")...).Exits(0))
	e2e.Fatal(t, e2e.Poll(ctx, 30*time.Second, checkStep, hostNames(fork+": an open command of the fork service")))
	return fork
}

// refusesWork holds where the command refused a new ws, and named each piece of the work and the
// flag that goes ahead.
func refusesWork(r e2e.Result, work ...string) error {
	if err := r.Exits(1); err != nil {
		return err
	}
	for _, want := range append(work, "--cut-work") {
		// A command whose output shows as it runs prints its errors there too.
		if !strings.Contains(r.Stdout, want) {
			return fmt.Errorf("got the refusal %q, want it to name %q", r.Stdout, want)
		}
	}
	return nil
}

// nextHostWS puts the second build in place of the host's ws, as install-build does.
func nextHostWS(ctx context.Context) error {
	if *nextWS == "" {
		return errors.New("-next-ws names no second build of ws for check 24")
	}
	if err := e2e.Run(ctx, "install", "-o", "0", "-g", "0", "-m", "0755", *nextWS, "/usr/local/bin/.ws.new").Exits(0); err != nil {
		return err
	}
	return e2e.Run(ctx, "mv", "-f", "/usr/local/bin/.ws.new", ws).Exits(0)
}
