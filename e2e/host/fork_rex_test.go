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

// rexStep is how often a poll of the Rex cases runs its probe.
const rexStep = 2 * time.Second

// rexSession is a forked session that Rex's action starts over the stand-in: its label, its fork,
// and the stand-in's log in the fork. A case sets each as it finds it.
type rexSession struct {
	label, fork, log string
}

// rexPoll is a case that runs the probe every rexStep until it holds, for at most bound. The
// fork's start and its log each wait as long as boot does.
func rexPoll(bound time.Duration, probe func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error { return e2e.Poll(ctx, bound, rexStep, probe) }
}

// end kills the session and drops its fork, where a case found its label.
func (s *rexSession) end(ctx context.Context) {
	if s.label != "" {
		rexMain(ctx, "kill", s.label)
		drop(ctx, s.label)
	}
}

// launched is a case that runs the Rex action with the arguments, and keeps the label it prints.
func (s *rexSession) launched(args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := rexMain(ctx, append(append([]string{"do", "ws_forked_claude"}, args...), "--json")...)
		s.label = strings.ReplaceAll(r.Text(), `"`, "")
		return r.Exits(0)
	}
}

// labelShaped holds where the action printed a label of s and twelve digits.
func (s *rexSession) labelShaped(context.Context) error {
	if !regexp.MustCompile(`(?m)^s[0-9]{12}$`).MatchString(s.label) {
		return fmt.Errorf("got the label %q, want s and twelve digits", s.label)
	}
	return nil
}

// forked holds where a fork of main holds the label, and keeps its name.
func (s *rexSession) forked(ctx context.Context) error {
	fork, err := labelled(ctx, s.label)
	if err != nil {
		return err
	}
	if fork == "" {
		return fmt.Errorf("main lists no fork of the label %s", s.label)
	}
	s.fork = fork
	return nil
}

// logLines gives the stand-in's log in the fork.
func (s *rexSession) logLines(ctx context.Context) e2e.Result {
	return guestFork(ctx, "exec", s.fork, "--", "cat", "/root/stand-in.log")
}

// logged holds where the stand-in's log in the fork holds a line, and keeps it.
func (s *rexSession) logged(ctx context.Context) error {
	r := s.logLines(ctx)
	s.log = r.Stdout
	if err := r.Exits(0); err != nil {
		return err
	}
	if s.log == "" {
		return fmt.Errorf("the stand-in's log in %s is empty", s.fork)
	}
	return nil
}

// runs is a case that holds where a line of the kept log is host=FORK and then the rest, a pattern.
func (s *rexSession) runs(rest string) func(context.Context) error {
	return func(context.Context) error {
		if !regexp.MustCompile(`(?m)^host=` + regexp.QuoteMeta(s.fork) + ` ` + rest + `$`).MatchString(s.log) {
			return fmt.Errorf("got the stand-in's log %q, want a line of host=%s %s", s.log, s.fork, rest)
		}
		return nil
	}
}

// ends is a case that ends the stand-in in the fork.
func (s *rexSession) ends(ctx context.Context) error {
	return guestFork(ctx, "exec", s.fork, "--", "touch", "/root/stand-in.stop").Exits(0)
}

// removed holds where main's list lacks a fork of the label. It fails where the list fails, which
// would show no fork too.
func (s *rexSession) removed(ctx context.Context) error {
	fork, err := labelled(ctx, s.label)
	if err != nil {
		return err
	}
	if fork != "" {
		return fmt.Errorf("main still lists the fork %s of the label %s", fork, s.label)
	}
	return nil
}

// unlabelled holds where the pane has dropped its fork label, as the line's tail renames it.
func (s *rexSession) unlabelled(ctx context.Context) error {
	r := rexMain(ctx, "block", "ls", "-s", s.label, "--json")
	if err := r.Exits(0); err != nil {
		return err
	}
	if strings.Contains(r.Stdout, "fork:"+s.label) || !strings.Contains(r.Stdout, `"shell"`) {
		return fmt.Errorf("got the pane's blocks %q, want a shell's and no fork:%s", r.Text(), s.label)
	}
	return nil
}

// forkRexSession holds the case of ws's Rex action, over a stand-in claude. The fork goes as the
// stand-in ends.
func forkRexSession(t *testing.T) {
	var s rexSession
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		s.end(ctx)
		rexMain(ctx, "kill", "ws-case-93")
		dropStandIn(ctx)
	})
	var block string
	e2e.Must(t, "main holds a stand-in claude", standIn("", true))
	e2e.Must(t, "rex makes a session in /tmp", func(ctx context.Context) error {
		return rexMain(ctx, "new", "ws-case-93", "--cwd", "/tmp").Exits(0)
	})
	e2e.Must(t, "the session's block is listed", func(ctx context.Context) error {
		r := rexMain(ctx, "block", "ls", "-s", "ws-case-93", "-q", "--short=false")
		block = r.Text()
		if err := r.Exits(0); err != nil {
			return err
		}
		return named(block, "the session ws-case-93 lists no block")(ctx)
	})
	// Rex's process method reads the cwd of the pane's shell.
	inTmp := regexp.MustCompile(`"cwd": ?"/tmp"`)
	e2e.Check(t, "its shell has started in /tmp", rexPoll(240*time.Second, func(ctx context.Context) error {
		r := rexMain(ctx, "block", "call", "-b", block, "process")
		if err := r.Exits(0); err != nil {
			return err
		}
		if !inTmp.MatchString(r.Stdout) {
			return fmt.Errorf("got the process %q, want its cwd /tmp", r.Text())
		}
		return nil
	}))

	e2e.Must(t, "rex do runs the action", s.launched("-b", block))
	e2e.Check(t, "the action prints a label of s and twelve digits", s.labelShaped)
	e2e.Check(t, "rex lists the session by it", func(ctx context.Context) error {
		r := rexMain(ctx, "ls")
		if err := r.Exits(0); err != nil {
			return err
		}
		for line := range strings.Lines(r.Stdout) {
			if f := strings.Fields(line); len(f) > 0 && f[0] == s.label {
				return nil
			}
		}
		return fmt.Errorf("got rex ls %q, want a session %s", r.Text(), s.label)
	})
	e2e.Check(t, "its pane is labelled fork:LABEL", func(ctx context.Context) error {
		if got := rexMain(ctx, "block", "ls", "-s", s.label, "--json").Stdout; !strings.Contains(got, `"fork:`+s.label+`"`) {
			return fmt.Errorf("got the pane's blocks %q, want the label fork:%s", got, s.label)
		}
		return nil
	})

	e2e.Check(t, "a fork of main takes the label", rexPoll(90*time.Second, s.forkedOrPane))
	e2e.Check(t, "the stand-in runs in the fork", rexPoll(boot, s.logged))
	e2e.Check(t, "it runs in the fork, plain, in the pane's directory, with REX_AUTOSTART=0",
		s.runs(`pwd=/tmp auto=0 args= id=[0-9a-f-]+`))

	e2e.Must(t, "the stand-in ends", s.ends)
	e2e.Check(t, "the fork goes as it ends", rexPoll(240*time.Second, s.removed))
	e2e.Check(t, "the pane says the fork was removed", rexPoll(240*time.Second, func(ctx context.Context) error {
		r := rexMain(ctx, "capture", "-s", s.label)
		if err := r.Exits(0); err != nil {
			return err
		}
		if !strings.Contains(r.Stdout, "fork: removed "+s.fork) {
			return fmt.Errorf("the pane does not say fork: removed %s", s.fork)
		}
		return nil
	}))
	e2e.Check(t, "the pane drops its label", rexPoll(240*time.Second, s.unlabelled))
}

// forkedOrPane is forked, with the pane and main's processes beside a fork that is missing. A trial's
// alone.
func (s *rexSession) forkedOrPane(ctx context.Context) error {
	err := s.forked(ctx)
	if err == nil {
		return nil
	}
	capture := rexMain(ctx, "capture", "-s", s.label)
	blocks := rexMain(ctx, "block", "ls", "-s", s.label, "--json")
	ps := e2e.Run(ctx, inMain("ps", "-eo", "pid,ppid,stat,etime,wchan:24,args")...)
	ids := rexMain(ctx, "block", "ls", "-s", s.label, "-q", "--short=false")
	var procs strings.Builder
	for id := range strings.FieldsSeq(ids.Stdout) {
		r := rexMain(ctx, "block", "call", "-b", id, "process")
		fmt.Fprintf(&procs, "%s: %s %s\n", id, r.Stdout, r.Stderr)
	}
	journal := e2e.Run(ctx, inMain("journalctl", "--no-pager", "-o", "short-precise", "-n", "120", "-u", "rex.service")...)
	return fmt.Errorf("%w\n--- the pane (%d):\n%s\n%s\n--- its blocks:\n%s\n--- their processes:\n%s\n--- main's processes:\n%s\n--- rex.service:\n%s",
		err, capture.Code, capture.Stdout, capture.Stderr, blocks.Stdout, procs.String(), ps.Stdout, journal.Stdout)
}
