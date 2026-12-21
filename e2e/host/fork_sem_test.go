package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkSem holds the cases of the semaphores: a holder in main keeps a fork of main waiting, and the
// holder's kill frees the slot for the fork.
func forkSem(t *testing.T) {
	ctx := t.Context()
	var holder, waiter *background
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		// The scripted case's end stopped both, as its context ended.
		holder.end(ctx)
		waiter.end(ctx)
		e2e.Run(ctx, inMain("pkill", "-KILL", "-f", "ws ubuntu guest sem run ci1")...)
		e2e.Run(ctx, inMain("pkill", "-KILL", "-f", "^sleep 300$")...)
		e2e.Run(ctx, inMain("rm", "-f", "/root/sem-held")...)
		drop(ctx, "s1")
	})
	free := semLists(`^ci1 +1 +- +-$`)
	e2e.Check(t, "main lists ci1 with its count of 1 and no holder", free)

	// s1 boots before the holder starts: a boot that outlasts the holder's sleep would free ci1
	// before the fork asks for it.
	e2e.Must(t, "main makes its fork s1", booting(inMain("/usr/local/bin/fork", "--label", "s1", "--", "true")...))
	name, err := labelled(ctx, "s1")
	e2e.Fatal(t, err)
	e2e.Must(t, "main lists its fork s1", func(context.Context) error {
		if name == "" {
			return errors.New("main lists no fork of the label s1")
		}
		return nil
	})

	holder = inBackground(ctx, inMain(ws, "ubuntu", "guest", "sem", "run", "ci1", "--", "sh", "-c", "touch /root/sem-held; exec sleep 300")...)
	e2e.Check(t, "a holder in main takes ci1 and runs its command within 30 s", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, ran(inMain("test", "-e", "/root/sem-held")...))
	})

	waiter = inBackground(ctx, "incus", "exec", name, "--", ws, "ubuntu", "guest", "sem", "run", "ci1", "--", "touch", "/root/sem-got")
	e2e.Check(t, "main's list names main holding ci1 and the fork waiting within 30 s", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step,
			semLists(`^ci1 +1 +main \(since [0-9]+[smhd]\) +`+regexp.QuoteMeta(name)+` \(since [0-9]+[smhd]\)$`))
	})
	e2e.Check(t, "the fork's command waits while main holds ci1", ran("incus", "exec", name, "--", "test", "!", "-e", "/root/sem-got"))

	e2e.Must(t, "the holder is killed", ran(inMain("pkill", "-KILL", "-f", "ws ubuntu guest sem run ci1")...))
	e2e.Check(t, "the fork's command runs within 30 s of the kill", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, ran("incus", "exec", name, "--", "test", "-e", "/root/sem-got"))
	})
	e2e.Check(t, "the fork's sem run ends within 30 s", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, waiter.ended)
	})
	e2e.Check(t, "the fork's sem run exits with its command's code", func(ctx context.Context) error {
		return waiter.end(ctx).Exits(0)
	})
	e2e.Check(t, "ci1 has no holder left within 10 s", func(ctx context.Context) error {
		return e2e.Poll(ctx, 10*time.Second, e2e.Step, free)
	})
}

// semLists is a case that holds where a line of main's sem list matches the pattern.
func semLists(pattern string) func(context.Context) error {
	line := regexp.MustCompile("(?m)" + pattern)
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, inMain(ws, "ubuntu", "guest", "sem", "list")...)
		if err := r.Exits(0); err != nil {
			return err
		}
		if !line.MatchString(r.Stdout) {
			return fmt.Errorf("got the list %q, want a line of %s", r.Text(), pattern)
		}
		return nil
	}
}

// background is a command that runs while the cases go on, as one that the shell ran by & did.
// Its context's end stops it.
type background struct {
	done chan struct{}
	r    e2e.Result
}

// semBound bounds a command in the background, as the shell's timeout 600 did.
const semBound = 600 * time.Second

// inBackground starts the command in the background.
func inBackground(ctx context.Context, args ...string) *background {
	b := &background{done: make(chan struct{})}
	go func() {
		b.r = e2e.Cmd{Args: args, Bound: semBound}.Run(ctx)
		close(b.done)
	}()
	return b
}

// ended holds where the command has ended.
func (b *background) ended(context.Context) error {
	select {
	case <-b.done:
		return nil
	default:
		return errors.New("the command still runs")
	}
}

// end waits for the command's end, or ctx's, and gives how it ended. It ends at once on a command
// never started.
func (b *background) end(ctx context.Context) e2e.Result {
	if b == nil {
		return e2e.Result{Code: -1}
	}
	select {
	case <-b.done:
		return b.r
	case <-ctx.Done():
		return e2e.Result{Code: -1}
	}
}
