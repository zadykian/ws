package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// check19Forks is WS_FORKS for check 19. Running is 5, so that a fork of the check still runs to
// nest in after four stops. Total is one past it, so that a create meets the total.
const check19Forks = "s/WS_FORKS: {running: 4, total: 16, depth: 2,/WS_FORKS: {running: 5, total: 6, depth: 2,/"

// bounds matches the line of reload that gives the service's bounds.
var bounds = regexp.MustCompile(`holds running ([0-9]+), total ([0-9]+), depth ([0-9]+)`)

// manyForks holds check 19 of the real machine's forks. main makes as many forks at once as
// WS_FORKS lets run, each with a container up, and the caps refuse the next. A create at the total removes the oldest clean fork, and a fork below depth is refused.
func manyForks(t *testing.T) {
	trialValues(t, check19Forks)
	e2e.Cleanup(t, 2*(boot+5*time.Minute), func(ctx context.Context) { sweep(ctx, "ws-check-19-") })
	var running, total int
	e2e.Must(t, "19 the service reloads", func(ctx context.Context) error {
		r := hostForks(ctx, "reload")
		if err := r.Exits(0); err != nil {
			return err
		}
		m := bounds.FindStringSubmatch(r.Stdout + r.Stderr)
		if m == nil {
			return fmt.Errorf("the reload printed %q, want its bounds", r.Stdout+r.Stderr)
		}
		running, _ = strconv.Atoi(m[1])
		total, _ = strconv.Atoi(m[2])
		return nil
	})
	sweep(t.Context(), "ws-check-19-")
	e2e.Must(t, "19 the host holds no fork", alone)
	t.Logf("main makes %d forks at once: total %d", running, total)

	starts := made(t.Context(), "ws-check-19", running)
	for k := 1; k <= running; k++ {
		eachFork(t, fmt.Sprintf("ws-check-19-f%d", k), starts[k-1])
	}
	e2e.Check(t, "19 a tenth of the memory is available", memoryOK)
	e2e.Must(t, "19 one more fork at running exits 75", func(ctx context.Context) error {
		return forkRun(ctx, boot, "ws-check-19-over", "true").Exits(75)
	})
	e2e.Must(t, "19 a stop of one fork", stopLabel("ws-check-19-f1"))
	e2e.Must(t, "19 one more fork passes after it", func(ctx context.Context) error {
		return forkRun(ctx, boot, "ws-check-19-more", "true").Exits(0)
	})
	e2e.Must(t, "19 a stop of another fork", stopLabel("ws-check-19-f2"))
	born, bornErr := bornLines(t.Context())
	e2e.Must(t, "19 a fork at total passes", func(ctx context.Context) error {
		return forkRun(ctx, boot, "ws-check-19-last", "true").Exits(0)
	})
	e2e.Check(t, "19 it removed the oldest clean fork, and no other", func(ctx context.Context) error {
		if bornErr != nil {
			return bornErr
		}
		return oldestWent(ctx, born)
	})
	e2e.Check(t, "19 the forks stay within total", func(ctx context.Context) error {
		rows, err := hostRows(ctx)
		if err != nil {
			return err
		}
		if len(rows) > total {
			return fmt.Errorf("%d forks exist, and total is %d", len(rows), total)
		}
		return nil
	})
	e2e.Must(t, "19 a stop of a third fork", stopOne)
	e2e.Must(t, "19 a stop of a fourth fork", stopOne)
	e2e.Must(t, "19 a fork below depth exits 77", nest19)
	e2e.Must(t, "19 a stop of each fork that runs", stopOurs)
	e2e.Check(t, "19 none of the forks runs", func(ctx context.Context) error {
		names, err := ours19(ctx, "running")
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return fmt.Errorf("still running: %s", strings.Join(names, " "))
		}
		return nil
	})
	sweep(t.Context(), "ws-check-19-")
	e2e.Check(t, "19 each of the forks is removed", func(ctx context.Context) error {
		left, err := labelsOf(ctx, "ws-check-19-")
		if err != nil {
			return err
		}
		if len(left) > 0 {
			return fmt.Errorf("still listed: %s", strings.Join(left, " "))
		}
		return nil
	})
}

// alone holds where the host holds no fork: running and total count every guest's forks.
func alone(ctx context.Context) error {
	rows, err := hostRows(ctx)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		names := make([]string, len(rows))
		for i, row := range rows {
			names[i] = row[0]
		}
		return fmt.Errorf("the host holds %s", strings.Join(names, " "))
	}
	return nil
}

// made starts main's forks PREFIX-f1 to PREFIX-fN together, each with a container up, and waits.
// A label ends in a letter, as create refuses a fork's name's form. The container's init passes
// SIGTERM on to sleep, so a fork's stop takes seconds, not the whole grace.
func made(ctx context.Context, prefix string, n int) []e2e.Result {
	starts := make([]e2e.Result, n)
	var wg sync.WaitGroup
	for k := range n {
		wg.Go(func() {
			starts[k] = forkRun(ctx, boot, fmt.Sprintf("%s-f%d", prefix, k+1), "docker", "run", "-d", "--init", "busybox", "sleep", "infinity")
		})
	}
	wg.Wait()
	return starts
}

// eachFork checks a fork of the check: its start, its line in the host's list, and its container.
func eachFork(t *testing.T, label string, start e2e.Result) {
	t.Helper()
	e2e.Check(t, "19 "+label+"'s start passed", func(context.Context) error { return start.Exits(0) })
	e2e.Check(t, "19 the host lists "+label+" running", listedAs(label, "running"))
	name, err := nameOf(t.Context(), label)
	if err != nil || name == "" {
		return
	}
	e2e.Check(t, "19 "+name+" runs a container", func(ctx context.Context) error {
		r := e2e.Run(ctx, "incus", "exec", name, "--", "docker", "ps", "-q")
		if err := r.Exits(0); err != nil {
			return err
		}
		if r.Text() == "" {
			return fmt.Errorf("%s's Docker runs no container", name)
		}
		return nil
	})
}

// memoryOK holds where a tenth of the host's memory, at least, is available.
func memoryOK(context.Context) error {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return err
	}
	kB := map[string]int{}
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) > 1 {
			kB[f[0]], _ = strconv.Atoi(f[1])
		}
	}
	if kB["MemAvailable:"]*10 < kB["MemTotal:"] {
		return fmt.Errorf("%d kB of %d kB are available", kB["MemAvailable:"], kB["MemTotal:"])
	}
	return nil
}
