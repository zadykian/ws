package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// poolForks is how many forks fill the pool: as many as the runner's WS_FORKS lets run, so no
	// other fork may run beside them.
	poolForks = 4
	// poolFillBound bounds a fork's writes till the pool refuses one, as the shell's forkrun did.
	poolFillBound = 3300 * time.Second
	// poolImage is the sparse file that holds Incus's pool on the runner (runner_test.go).
	poolImage = "/mnt/ws-pool.img"
	// gib is a GiB in bytes.
	gib = 1 << 30
	// poolLeft is what the pool's root keeps writable for the forks' fill, as poolHold's
	// refreservation takes the rest: the fill then reaches the pool's refusal in seconds.
	poolLeft = 4 * gib
	// poolHold is the dataset of that refreservation, never mounted.
	poolHold = "ws/ws-check-26"
	// poolSlack is what the pool may keep of the forks after their removal: half a fork's share
	// of poolLeft, so that one fork left behind fails the check.
	poolSlack = poolLeft / poolForks / 2
)

// fillScript writes 1 GiB files in a fork till a write fails, and prints that error. It keeps dd's
// error in a variable, as a file on the full pool would take none of it.
const fillScript = `i=0; while err=$(dd if=/dev/urandom of=/root/fill-$i bs=1M count=1024 status=none 2>&1); do i=$((i + 1)); done; printf '%s\n' "$err"`

// poolFull holds check 26 of the real machine's forks. Forks fill the pool till a write fails for
// it, and main still writes beside them. The pool's space comes back as they go.
func poolFull(t *testing.T) {
	e2e.Cleanup(t, poolForks*(boot+5*time.Minute), func(ctx context.Context) { sweep(ctx, "ws-check-26-") })
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) { e2e.Run(ctx, "zfs", "destroy", poolHold) })
	free, err := poolFree(t.Context())
	e2e.Fatal(t, err)
	starts := poolRun(t.Context(), boot, nil, "true")
	e2e.Fatal(t, reserve(t.Context()))
	e2e.Fatal(t, backed(t.Context()))
	t.Logf("the pool has %d bytes free, and %s reserves all but %d of them: %d forks write 1 GiB files into it", free, poolHold, poolLeft, poolForks)
	fills := poolRun(t.Context(), poolFillBound, starts, "sh", "-c", fillScript)
	for k, fill := range fills {
		label := fmt.Sprintf("ws-check-26-f%d", k+1)
		t.Logf("%s: %s", label, fill.Text())
		e2e.Check(t, "26 the write of "+label+" failed for the pool", func(context.Context) error {
			if err := starts[k].Exits(0); err != nil {
				return fmt.Errorf("the fork's start: %w", err)
			}
			return poolRefused(fill)
		})
	}
	e2e.Check(t, "26 main writes 1 GiB meanwhile", func(ctx context.Context) error {
		return e2e.Cmd{Args: inMain("sh", "-c", `trap "rm -f /root/ws-check-26" EXIT; dd if=/dev/urandom of=/root/ws-check-26 bs=1M count=1024 status=none`),
			Bound: fillBound}.Run(ctx).Exits(0)
	})
	sweep(t.Context(), "ws-check-26-")
	e2e.Check(t, "26 the pool's space is back after the removal", func(ctx context.Context) error {
		return e2e.Poll(ctx, 2*time.Minute, checkStep, func(ctx context.Context) error {
			now, err := poolFree(ctx)
			if err != nil {
				return err
			}
			if now < free-poolSlack {
				return fmt.Errorf("the pool holds %d bytes free, below %d", now, free-poolSlack)
			}
			return nil
		})
	})
}

// poolRun runs the command in check 26's forks together, each made as it runs, and waits. It skips
// a fork whose run in after failed. The forks start before reserve, or a boot would race the fills
// for poolLeft.
func poolRun(ctx context.Context, bound time.Duration, after []e2e.Result, args ...string) []e2e.Result {
	runs := make([]e2e.Result, poolForks)
	var wg sync.WaitGroup
	for k := range poolForks {
		if after != nil && after[k].Exits(0) != nil {
			continue
		}
		wg.Go(func() { runs[k] = forkRun(ctx, bound, fmt.Sprintf("ws-check-26-f%d", k+1), args...) })
	}
	wg.Wait()
	return runs
}

// poolFree gives the bytes that the pool ws has free.
func poolFree(ctx context.Context) (int64, error) {
	got, err := text(ctx, "zpool", "list", "-Hp", "-o", "free", "ws")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(got, 10, 64)
}

// available gives the bytes that the pool's root dataset can still write.
func available(ctx context.Context) (int64, error) {
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "available", "ws")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(got, 10, 64)
}

// reserve makes poolHold, whose refreservation takes all but poolLeft of the root's available
// bytes. Main's volume keeps its own reservation, so main still writes. A root of poolLeft or less
// gets no reservation.
func reserve(ctx context.Context) error {
	writable, err := available(ctx)
	if err != nil {
		return err
	}
	if writable <= poolLeft {
		return nil
	}
	return e2e.Run(ctx, "zfs", "create", "-o", "mountpoint=none", "-o", fmt.Sprintf("refreservation=%d", writable-poolLeft), poolHold).Exits(0)
}

// backed holds where the disk under the pool's sparse file can take what the forks and main write.
// The forks fill the root dataset's available bytes, as zpool's FREE counts reserved space free,
// and main writes 1 GiB into its reservation. A full disk would fail the pool's writes.
func backed(ctx context.Context) error {
	writable, err := available(ctx)
	if err != nil {
		return err
	}
	got, err := text(ctx, "df", "--output=avail", "-B1", poolImage)
	if err != nil {
		return err
	}
	fields := strings.Fields(got)
	if len(fields) == 0 {
		return fmt.Errorf("df gave %q, want the bytes available", got)
	}
	avail, err := strconv.ParseInt(fields[len(fields)-1], 10, 64)
	if err != nil {
		return err
	}
	if want := writable + gib; avail < want {
		return fmt.Errorf("the disk under %s holds %d bytes, fewer than the %d that the forks and main write, so the forks cannot fill the pool", poolImage, avail, want)
	}
	return nil
}

// poolRefused holds where the fork's last write failed as the pool was full. A fork's own quota
// may stop it first, which proves nothing of the pool.
func poolRefused(fill e2e.Result) error {
	if err := fill.Exits(0); err != nil {
		return err
	}
	switch out := fill.Text(); {
	case strings.Contains(out, "No space left on device"):
		return nil
	case strings.Contains(out, "Disk quota exceeded"):
		return errors.New("the fork's own quota stopped it, so the forks did not fill the pool")
	default:
		return fmt.Errorf("no write failed: %q", out)
	}
}
