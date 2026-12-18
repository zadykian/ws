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
	// poolForks is how many forks fill the pool, the shell's count by default.
	poolForks = 4
	// poolFillBound bounds a fork's writes till the pool refuses one, as the shell's forkrun did.
	poolFillBound = 3300 * time.Second
	// poolImage is the sparse file that holds Incus's pool on the runner (runner_test.go).
	poolImage = "/mnt/ws-pool.img"
	// gib is a GiB in bytes.
	gib = 1 << 30
)

// fillScript writes 1 GiB files in a fork till a write fails, and prints that error. It keeps dd's
// error in a variable, as a file on the full pool would take none of it.
const fillScript = `i=0; while err=$(dd if=/dev/urandom of=/root/fill-$i bs=1M count=1024 status=none 2>&1); do i=$((i + 1)); done; printf '%s\n' "$err"`

// poolFull holds check 26 of the real machine's forks. Forks fill the pool till a write fails for
// it, and main still writes beside them. The pool's space comes back as they go.
func poolFull(t *testing.T) {
	e2e.Cleanup(t, poolForks*(boot+5*time.Minute), func(ctx context.Context) { sweep(ctx, "ws-check-26-") })
	free, err := poolFree(t.Context())
	halt(t, err)
	halt(t, backed(t.Context()))
	t.Logf("the pool has %d bytes free: %d forks write 1 GiB files into it", free, poolForks)
	fills := make([]e2e.Result, poolForks)
	var wg sync.WaitGroup
	for k := range poolForks {
		wg.Go(func() {
			fills[k] = forkRun(t.Context(), poolFillBound, fmt.Sprintf("ws-check-26-f%d", k+1), "sh", "-c", fillScript)
		})
	}
	wg.Wait()
	for k, fill := range fills {
		label := fmt.Sprintf("ws-check-26-f%d", k+1)
		t.Logf("%s: %s", label, fill.Text())
		e2e.Check(t, "26 the write of "+label+" failed for the pool", func(context.Context) error { return poolRefused(fill) })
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
			if now < free-2*gib {
				return fmt.Errorf("the pool holds %d bytes free, below %d", now, free-2*gib)
			}
			return nil
		})
	})
}

// poolFree gives the bytes that the pool ws has free.
func poolFree(ctx context.Context) (int64, error) {
	got, err := text(ctx, "zpool", "list", "-Hp", "-o", "free", "ws")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(got, 10, 64)
}

// backed holds where the disk under the pool's sparse file can take what the forks and main write.
// The forks fill the root dataset's available bytes, as zpool's FREE counts reserved space free,
// and main writes 1 GiB into its reservation. A full disk would fail the pool's writes.
func backed(ctx context.Context) error {
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "available", "ws")
	if err != nil {
		return err
	}
	writable, err := strconv.ParseInt(got, 10, 64)
	if err != nil {
		return err
	}
	got, err = text(ctx, "df", "--output=avail", "-B1", poolImage)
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
