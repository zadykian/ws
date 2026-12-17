package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkReenter holds the case of ws's re-entry action, once a forked session's Rex server stops and
// its restart brings the pane back as a shell.
func forkReenter(t *testing.T) {
	var s rexSession
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		s.end(ctx)
		dropStandIn(ctx)
		e2e.Run(ctx, inMain("rm", "-rf", "/root/.claude/projects/p94")...)
	})
	// restored holds where the session is listed again, its pane labelled fork:LABEL.
	restored := func(ctx context.Context) error {
		r := rexMain(ctx, "ls", "--json")
		if err := r.Exits(0); err != nil {
			return err
		}
		if !strings.Contains(r.Stdout, `"`+s.label+`"`) {
			return fmt.Errorf("got rex ls %q, want the session %s", r.Text(), s.label)
		}
		blocks := rexMain(ctx, "block", "ls", "-s", s.label, "--json")
		if err := blocks.Exits(0); err != nil {
			return err
		}
		if !strings.Contains(blocks.Stdout, `"fork:`+s.label+`"`) {
			return fmt.Errorf("got the pane's blocks %q, want the label fork:%s", blocks.Text(), s.label)
		}
		return nil
	}
	press := func(ctx context.Context) e2e.Result { return rexMain(ctx, "do", "ws_reenter_forks", "--json") }
	// pressed holds where the action entered the label's pane alone.
	pressed := func(ctx context.Context) error { return printed(press(ctx), `"`+s.label+`"`) }
	// lines gives how many lines the stand-in's log holds in the fork.
	lines := func(ctx context.Context) (int, error) {
		r := s.logLines(ctx)
		return strings.Count(r.Stdout, "\n"), r.Exits(0)
	}

	e2e.Must(t, "main holds a stand-in claude", standIn("p94", true))
	e2e.Must(t, "rex do starts a forked session", s.launched())
	e2e.Check(t, "the action prints a label of s and twelve digits", s.labelShaped)
	e2e.Check(t, "a fork of main takes the label", rexPoll(boot, s.forked))
	e2e.Check(t, "the stand-in runs in the fork", rexPoll(boot, s.logged))
	e2e.Check(t, "it runs plain, in root's home, with REX_AUTOSTART=0", s.runs(`pwd=/root auto=0 args= id=[0-9a-f-]+`))
	id := lastID(s.log)

	e2e.Must(t, "Rex's server stops", func(ctx context.Context) error { return rexMain(ctx, "server", "stop").Exits(0) })
	e2e.Check(t, "the session and its labelled pane come back", rexPoll(240*time.Second, restored))
	e2e.Check(t, "the fork is still listed", rexPoll(240*time.Second, s.forked))
	e2e.Must(t, "the press enters the pane", rexPoll(240*time.Second, pressed))
	e2e.Check(t, "the stand-in runs again in the same fork with the resume's arguments",
		rexPoll(240*time.Second, func(ctx context.Context) error {
			r := s.logLines(ctx)
			if err := r.Exits(0); err != nil {
				return err
			}
			want := "host=" + s.fork + " pwd=/root auto=0 args=--resume " + id + " id=" + id
			for line := range strings.Lines(r.Stdout) {
				if strings.TrimSuffix(line, "\n") == want {
					return nil
				}
			}
			return fmt.Errorf("got the stand-in's log %q, want the line %q", r.Text(), want)
		}))
	var count int
	e2e.Must(t, "the stand-in's log is read", func(ctx context.Context) error {
		var err error
		count, err = lines(ctx)
		return err
	})
	e2e.Must(t, "a second press prints no label", func(ctx context.Context) error { return printed(press(ctx), `""`) })
	pause(t.Context(), time.Now().Add(10*time.Second))
	e2e.Check(t, "it starts nothing", func(ctx context.Context) error {
		n, err := lines(ctx)
		if err != nil {
			return err
		}
		if err := e2e.Equal(n, count); err != nil {
			return fmt.Errorf("the stand-in's log lines: %w", err)
		}
		return nil
	})

	old := s.fork
	e2e.Must(t, "Rex's server stops again", func(ctx context.Context) error { return rexMain(ctx, "server", "stop").Exits(0) })
	e2e.Check(t, "the session and its pane come back again", rexPoll(240*time.Second, restored))
	e2e.Must(t, "the fork is removed by hand", func(ctx context.Context) error {
		return guestFork(ctx, "remove", "--force", old).Exits(0)
	})
	e2e.Must(t, "the press enters the pane", rexPoll(240*time.Second, pressed))
	e2e.Check(t, "a new fork takes the label", rexPoll(boot, s.forked))
	e2e.Check(t, "it is not the old one", func(context.Context) error {
		if s.fork == old {
			return fmt.Errorf("got the fork %s again, want a new one", old)
		}
		return nil
	})
	e2e.Check(t, "the stand-in runs in it", rexPoll(boot, s.logged))
	e2e.Check(t, "it runs plain, with no resume", s.runs(`pwd=/root auto=0 args= id=[0-9a-f-]+`))

	e2e.Must(t, "the stand-in ends", s.ends)
	e2e.Check(t, "the fork goes as it ends", rexPoll(240*time.Second, s.removed))
	e2e.Check(t, "the pane drops its label", rexPoll(240*time.Second, s.unlabelled))
	e2e.Must(t, "a press prints no label", func(ctx context.Context) error { return printed(press(ctx), `""`) })
	e2e.Check(t, "the host's plan exits 0", hostPlan)
	idleSession(t)
}
