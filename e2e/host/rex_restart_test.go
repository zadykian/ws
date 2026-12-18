package host

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// rexLabel is the session that outlives main's restart.
const rexLabel = "ws-restart-check"

// TestRexRestart checks that root's Rex server in main comes back with its session after main
// restarts (ubuntu/roles/rex/README.md#a-reboot). Its step runs last, as the cases before count on
// a main that never restarted.
//
//nolint:paralleltest // the cases share one machine
func TestRexRestart(t *testing.T) {
	e2e.Gate(t)
	user := func(args ...string) []string {
		return inAt("main", slices.Concat([]string{"systemctl", "--user", "-M", "root@"}, args)...)
	}
	// The first case is rex-server's check, which the plan to 0 ran before. It stays as the
	// restart's precondition.
	e2e.Check(t, "root's rex.socket is enabled in main", printing("enabled", user("is-enabled", "rex.socket")...))
	e2e.Check(t, "rex ls answers in main", func(ctx context.Context) error { return rexMain(ctx, "ls").Exits(0) })
	e2e.Must(t, "rex makes a session in main", func(ctx context.Context) error {
		return rexMain(ctx, "new", rexLabel, "--cwd", "/root").Exits(0)
	})
	e2e.Check(t, "rex lists the session", rexListed)
	e2e.Must(t, "main restarts", func(ctx context.Context) error {
		return e2e.Cmd{Args: []string{"incus", "restart", "main"}, Bound: 150 * time.Second}.Run(ctx).Exits(0)
	})
	// Lingering starts root's rex.socket at boot.
	e2e.Check(t, "root's rex.socket listens within 2 minutes after main restarts", func(ctx context.Context) error {
		return e2e.Poll(ctx, 120*time.Second, e2e.Step, ran(user("is-active", "--quiet", "rex.socket")...))
	})
	e2e.Check(t, "rex lists the session after main restarts", rexListed)
	e2e.Check(t, "the socket's server answers, which runs on when empty", func(ctx context.Context) error {
		r := rexMain(ctx, "server", "status")
		if err := r.Exits(0); err != nil {
			return err
		}
		if !slices.Contains(strings.Split(r.Stdout, "\n"), "exit-empty: false") {
			return errors.New("no line of the server's status is exit-empty: false")
		}
		return nil
	})
	restore(t)
}

// rexListed holds where rex ls in main lists the session.
func rexListed(ctx context.Context) error {
	r := rexMain(ctx, "ls")
	if err := r.Exits(0); err != nil {
		return err
	}
	for line := range strings.Lines(r.Stdout) {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == rexLabel {
			return nil
		}
	}
	return fmt.Errorf("rex ls lists no %s:\n%s", rexLabel, r.Stdout)
}
