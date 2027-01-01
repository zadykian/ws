package host

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// outageTable is the cases' own table of nft, which no unit of ws writes or flushes.
const outageTable = "ws_ci_github"

// githubNames are the names that ws and its tools reach GitHub by.
var githubNames = []string{"github.com", "api.github.com", "codeload.github.com", "raw.githubusercontent.com",
	"objects.githubusercontent.com", "release-assets.githubusercontent.com"}

// githubBlocks are the IPv4 blocks of GitHub's own that api.github.com/meta lists. They hold where a
// name moves to a new address in the cases. The names' servers in Azure lie outside them, and a
// runner has no IPv6.
var githubBlocks = []string{"140.82.112.0/20", "143.55.64.0/20", "185.199.108.0/22", "192.30.252.0/22"}

// outage holds the cases of a host without GitHub: a run by hand and its plan go on with the clone
// in place, and the timer's run fails. The stand-in repository is moved away, and the host and its
// guests reach none of GitHub's addresses, so a later step that needs GitHub fails the run.
func (w *secretsWork) outage(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	before, err := secretsSums()
	e2e.Fatal(t, err)
	date, err := text(ctx, "git", "-C", w.seed, "log", "-1", "--format=%ci")
	e2e.Fatal(t, err)
	addrs, err := githubAddrs(ctx)
	e2e.Fatal(t, err)
	back, err := w.githubDown(ctx, addrs)
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		if err := back(ctx); err != nil {
			t.Error(err)
		}
	})
	e2e.Fatal(t, err)
	line := "going on with the clone in place, whose last commit is of " + date
	// The task's line and git's own say cannot, so these runs stay outside the warnings check.
	goesOn := func(args ...string) func(context.Context) error {
		return func(ctx context.Context) error {
			r := e2e.Cmd{Args: slices.Concat(secretsPlain, args), Bound: 3 * time.Minute, Show: os.Stdout}.Run(ctx)
			w.out.WriteString(r.Stdout + r.Stderr)
			if err := r.Exits(0); err != nil {
				return err
			}
			if !strings.Contains(r.Stdout+r.Stderr, line) {
				return fmt.Errorf("the run never says %q", line)
			}
			return nil
		}
	}
	e2e.Must(t, "a run by hand without GitHub goes on with the clone in place", goesOn())
	e2e.Check(t, "the run without GitHub keeps the fleet key and the credentials", secretsKept(before))
	e2e.Check(t, "a plan without GitHub leaves nothing to do", goesOn("--plan"))
	e2e.Check(t, "GitHub stays out of reach through the run and the plan", githubRefuses(addrs))
	e2e.Must(t, "the timer's run without GitHub fails", func(ctx context.Context) error {
		return w.refusedRun(ctx, "the timer's run without GitHub", "secrets: cannot fetch ", "WS_SECRETS_IF_MOVED=1")
	})
	e2e.Fatal(t, back(ctx))
}

// githubAddrs resolves GitHub's names to their IPv4 addresses.
func githubAddrs(ctx context.Context) ([]string, error) {
	var addrs []string
	for _, name := range githubNames {
		found, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", name)
		if err != nil {
			return nil, err
		}
		for _, addr := range found {
			addrs = append(addrs, addr.Unmap().String())
		}
	}
	slices.Sort(addrs)
	return slices.Compact(addrs), nil
}

// githubDown takes GitHub out of reach of the host and its guests, at addrs and at GitHub's own blocks.
// The runner's user keeps it, as the job's agent reports there. back ends the outage, also one that
// began in part, and a second call of it does nothing.
func (w *secretsWork) githubDown(ctx context.Context, addrs []string) (back func(context.Context) error, err error) {
	repo := filepath.Join(w.dir, "secrets.git")
	ended := false
	back = func(ctx context.Context) error {
		if ended {
			return nil
		}
		ended = true
		err := os.Rename(repo+".away", repo)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return errors.Join(err, e2e.Run(ctx, "nft", "destroy", "table", "inet", outageTable).Exits(0))
	}
	runner, err := strconv.ParseUint(os.Getenv("SUDO_UID"), 10, 32)
	if err != nil {
		return back, fmt.Errorf("the runner's user, by sudo's SUDO_UID: %w", err)
	}
	if err := os.Rename(repo, repo+".away"); err != nil {
		return back, err
	}
	table := fmt.Sprintf(`table inet %s {
	set github {
		type ipv4_addr
		flags interval
		auto-merge
		elements = { %s }
	}
	chain output {
		type filter hook output priority 0; policy accept;
		meta skuid != %d ip daddr @github reject
	}
	chain forward {
		type filter hook forward priority 0; policy accept;
		ip daddr @github reject
	}
}
`, outageTable, strings.Join(slices.Concat(githubBlocks, addrs), ", "), runner)
	return back, e2e.Cmd{Args: []string{"nft", "-f", "-"}, Stdin: strings.NewReader(table)}.Run(ctx).Exits(0)
}

// githubRefuses holds where no address of addrs takes a connection of root's.
func githubRefuses(addrs []string) func(context.Context) error {
	return func(ctx context.Context) error {
		for _, addr := range addrs {
			conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(addr, "443"))
			if err == nil {
				return errors.Join(fmt.Errorf("GitHub answers at %s", addr), conn.Close())
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				return fmt.Errorf("%s is out of reach by another cause than the table: %w", addr, err)
			}
		}
		return nil
	}
}
