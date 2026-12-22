package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// idleRepo is the repository in main whose pane check 27's forked session starts in.
	idleRepo = "/root/w27"
	// grace is how long check 27 lets the pane's line run after its claude ends, as the shell's
	// GRACE did by default.
	grace = 20 * time.Second
	// idleWait bounds the wait for the fork's idle stop, as the shell's wait did by default.
	idleWait = 900 * time.Second
)

// inIdleRepo matches the process of a pane whose shell runs in idleRepo.
var inIdleRepo = regexp.MustCompile(`"cwd": ?"` + idleRepo + `"`)

// idleSession is check 27 of the real machine's forks, which runs inside 80-idle's waits and
// under its WS_FORKS, idle at 40 seconds. A forked session's claude ends, and the guard keeps its
// fork, which holds a commit. The idle sweep stops the fork, and main's Rex enters the pane again:
// the fork runs a claude that resumes its record. A stand-in claude and a commit make the state
// that a person made by hand.
type idleSession struct {
	s rexSession
	n string
}

// sessionKept starts check 27's session, ends its claude, and checks that the guard keeps its fork.
// A failure to start it stops the scripted case, and its cleanup ends the session.
func sessionKept(t *testing.T) *idleSession {
	t.Helper()
	i := &idleSession{}
	e2e.Cleanup(t, boot+5*time.Minute, i.end)
	ctx := t.Context()
	e2e.Fatal(t, standIn("p27", true)(ctx))
	e2e.Fatal(t, e2e.Run(ctx, inMain("sh", "-c", "mkdir -p "+idleRepo+" && cd "+idleRepo+" && git init -q && echo a >one && git add one && "+
		"git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m one")...).Exits(0))
	e2e.Fatal(t, rexMain(ctx, "new", "ws-check-27", "--cwd", idleRepo).Exits(0))
	block, err := text(ctx, inAt("main", "rex", "block", "ls", "-s", "ws-check-27", "-q", "--short=false")...)
	e2e.Fatal(t, err)
	e2e.Fatal(t, e2e.Poll(ctx, 240*time.Second, rexStep, func(ctx context.Context) error {
		r := rexMain(ctx, "block", "call", "-b", block, "process")
		if err := r.Exits(0); err != nil {
			return err
		}
		if !inIdleRepo.MatchString(r.Stdout) {
			return fmt.Errorf("got the process %q, want its cwd %s", r.Text(), idleRepo)
		}
		return nil
	}))
	e2e.Fatal(t, i.s.launched("-b", block)(ctx))
	e2e.Fatal(t, rexPoll(forkMade, i.s.forked)(ctx))
	e2e.Fatal(t, rexPoll(boot, i.s.logged)(ctx))
	e2e.Fatal(t, guestFork(ctx, "exec", i.s.fork, "--", "sh", "-c", "cd "+idleRepo+" && echo b >two && git add two && "+
		"git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m two").Exits(0))

	e2e.Must(t, "27 the host lists a fork of "+i.s.label, func(ctx context.Context) error {
		var err error
		if i.n, err = nameOf(ctx, i.s.label); err != nil {
			return err
		}
		if i.n == "" {
			return fmt.Errorf("the host lists no fork of main labelled %s", i.s.label)
		}
		return nil
	})
	if e2e.Run(ctx, "incus", "exec", i.n, "--", "pkill", "-TERM", "-f", "[c]laude").Exits(0) != nil {
		t.Logf("no claude of %s took SIGTERM", i.n)
	}
	e2e.Check(t, "27 the guard keeps "+i.n, func(ctx context.Context) error {
		pause(ctx, time.Now().Add(grace))
		if err := listedAs(i.s.label, "running")(ctx); err != nil {
			return fmt.Errorf("the fork is gone, though it holds a commit: %w", err)
		}
		return nil
	})
	return i
}

// reentered checks that the idle sweep stopped the session's fork and that main's Rex enters its
// pane again. It then ends the session, so that its fork runs beside none of 80-idle's later cases.
func (i *idleSession) reentered(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	t.Logf("%s waits for its idle stop: up to %s", i.n, idleWait)
	if e2e.Poll(ctx, idleWait, checkStep, listedAs(i.s.label, "stopped")) != nil {
		t.Logf("%s is not stopped after %s", i.n, idleWait)
	}
	e2e.Must(t, "27 the guest's Rex enters the pane of "+i.s.label, func(ctx context.Context) error {
		r := rexMain(ctx, "do", "ws_reenter_forks", "--json")
		if !strings.Contains(r.Stdout+r.Stderr, i.s.label) {
			return fmt.Errorf("rex entered: %q", r.Stdout+r.Stderr)
		}
		return nil
	})
	e2e.Check(t, "27 the host lists "+i.s.label+" running", func(ctx context.Context) error {
		return e2e.Poll(ctx, 120*time.Second, checkStep, listedAs(i.s.label, "running"))
	})
	e2e.Check(t, "27 the claude of "+i.n+" resumes its record", func(ctx context.Context) error {
		return e2e.Poll(ctx, 120*time.Second, checkStep, resumed(i.n))
	})
	i.end(ctx)
}

// end kills the session, drops its fork, and takes its stand-in and repository out of main. A
// second end finds nothing left to drop.
func (i *idleSession) end(ctx context.Context) {
	i.s.end(ctx)
	rexMain(ctx, "kill", "ws-check-27")
	dropStandIn(ctx)
	e2e.Run(ctx, inMain("rm", "-rf", idleRepo, "/root/.claude/projects/p27")...)
}

// resumed is a probe that holds where the fork runs a claude with --resume and the id of the
// fork's own record.
func resumed(fork string) func(context.Context) error {
	record := regexp.MustCompile(`"fork":"` + regexp.QuoteMeta(fork) + `".*"id":"([^"]*)"`)
	return func(ctx context.Context) error {
		records, err := text(ctx, "incus", "exec", fork, "--", "find", "/var/lib/ws/claude-sessions", "-name", "*.json", "-exec", "cat", "{}", "+")
		if err != nil {
			return err
		}
		id := ""
		for line := range strings.Lines(records) {
			if m := record.FindStringSubmatch(line); m != nil {
				id = m[1]
				break
			}
		}
		if id == "" {
			return fmt.Errorf("got the records %q, want one of %s with an id", records, fork)
		}
		return e2e.Run(ctx, "incus", "exec", fork, "--", "pgrep", "-f", "[c]laude.* --resume "+id).Exits(0)
	}
}
