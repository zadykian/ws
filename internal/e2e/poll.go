package e2e

import (
	"context"
	"fmt"
	"time"
)

// Step is how often a poll runs its probe, as the shell's waits did by default.
const Step = time.Second

// Poll runs probe every step until it passes or bound has passed since the first run. A slow probe
// thus gets its whole bound. Where it never passes, the error is its last one, wrapped in ErrBound.
func Poll(ctx context.Context, bound, step time.Duration, probe func(context.Context) error) error {
	start := time.Now()
	for {
		err := probe(ctx)
		if err == nil {
			return nil
		}
		if time.Since(start) >= bound {
			return fmt.Errorf("%w of %s, and the probe's last error: %w", ErrBound, bound, err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the poll stopped as its test ended: %w", ctx.Err())
		case <-time.After(step):
		}
	}
}
