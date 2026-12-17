package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// forkReview holds the cases of the review rounds' commands, in main, which is no fork and takes no
// WS_REVIEW. The host job's reviewer guest is review, by default, but the host holds no claude
// token before the secrets' cases, so no round runs here. Each command runs with no token on its
// standard input.
func forkReview(t *testing.T) {
	ctx := t.Context()
	// A call outside a fork is refused.
	e2e.Run(ctx, inMain(ws, "ubuntu", "guest", "review", "run", "acme/ws#1")...)
	e2e.Check(t, "it binds no pull request in main", ran(inMain("test", "!", "-e", "/var/lib/ws/review/pr")...))
	// A round's call on a host with no claude token is refused.
	round := e2e.Run(ctx, inMain(ws, "ubuntu", "guest", "review", "round", "acme/ws#1")...)
	e2e.Check(t, "it says the host holds no claude token", func(context.Context) error {
		if !strings.Contains(round.Stderr, "the host holds no claude token for reviews") {
			return fmt.Errorf("got the round's stderr %q, want it to say the host holds no claude token", round.Stderr)
		}
		return nil
	})
	manyForks(t)
	poolFull(t)
}
