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

// idleSession holds check 27 of the real machine's forks, which ubuntu/checks/forks-life.sh ran.
// A forked session's claude ends, and the guard keeps its fork, which holds a commit. The idle
// sweep stops the fork, and main's Rex enters the pane again: the fork runs a claude that resumes
// its record. A stand-in claude, a commit and WS_FORKS idle at a minute make the state that a
// person made by hand.
func idleSession(t *testing.T) {
	var s rexSession
	trialValues(t, "s/idle: 30m/idle: 1m/")
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		s.end(ctx)
		rexMain(ctx, "kill", "ws-check-27")
		dropStandIn(ctx)
		e2e.Run(ctx, inMain("rm", "-rf", idleRepo, "/root/.claude/projects/p27")...)
	})
	ctx := t.Context()
	halt(t, hostForks(ctx, "reload").Exits(0))
	halt(t, standIn("p27", true)(ctx))
	halt(t, e2e.Run(ctx, inMain("sh", "-c", "mkdir -p "+idleRepo+" && cd "+idleRepo+" && git init -q && echo a >one && git add one && "+
		"git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m one")...).Exits(0))
	halt(t, rexMain(ctx, "new", "ws-check-27", "--cwd", idleRepo).Exits(0))
	block, err := text(ctx, inAt("main", "rex", "block", "ls", "-s", "ws-check-27", "-q", "--short=false")...)
	halt(t, err)
	halt(t, e2e.Poll(ctx, 240*time.Second, rexStep, func(ctx context.Context) error {
		r := rexMain(ctx, "block", "call", "-b", block, "process")
		if err := r.Exits(0); err != nil {
			return err
		}
		if !inIdleRepo.MatchString(r.Stdout) {
			return fmt.Errorf("got the process %q, want its cwd %s", r.Text(), idleRepo)
		}
		return nil
	}))
	halt(t, s.launched("-b", block)(ctx))
	halt(t, rexPoll(boot, s.forked)(ctx))
	halt(t, rexPoll(boot, s.logged)(ctx))
	halt(t, guestFork(ctx, "exec", s.fork, "--", "sh", "-c", "cd "+idleRepo+" && echo b >two && git add two && "+
		"git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m two").Exits(0))

	var n string
	e2e.Must(t, "27 the host lists a fork of "+s.label, func(ctx context.Context) error {
		var err error
		if n, err = nameOf(ctx, s.label); err != nil {
			return err
		}
		if n == "" {
			return fmt.Errorf("the host lists no fork of main labelled %s", s.label)
		}
		return nil
	})
	if e2e.Run(ctx, "incus", "exec", n, "--", "pkill", "-TERM", "-f", "[c]laude").Exits(0) != nil {
		t.Logf("no claude of %s took SIGTERM", n)
	}
	e2e.Check(t, "27 the guard keeps "+n, func(ctx context.Context) error {
		pause(ctx, time.Now().Add(grace))
		if err := listedAs(s.label, "running")(ctx); err != nil {
			return fmt.Errorf("the fork is gone, though it holds a commit: %w", err)
		}
		return nil
	})
	t.Logf("%s waits for its idle stop: up to %s", n, idleWait)
	if e2e.Poll(ctx, idleWait, checkStep, listedAs(s.label, "stopped")) != nil {
		t.Logf("%s is not stopped after %s", n, idleWait)
	}
	e2e.Must(t, "27 the guest's Rex enters the pane of "+s.label, func(ctx context.Context) error {
		r := rexMain(ctx, "do", "ws_reenter_forks", "--json")
		if !strings.Contains(r.Stdout+r.Stderr, s.label) {
			return fmt.Errorf("rex entered: %q", r.Stdout+r.Stderr)
		}
		return nil
	})
	e2e.Check(t, "27 the host lists "+s.label+" running", func(ctx context.Context) error {
		return e2e.Poll(ctx, 120*time.Second, checkStep, listedAs(s.label, "running"))
	})
	e2e.Check(t, "27 the claude of "+n+" resumes its record", func(ctx context.Context) error {
		return e2e.Poll(ctx, 120*time.Second, checkStep, resumed(n))
	})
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
