package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 20 on review: the fork cases fork main alone, and a fork of the second
// guest must hold the same ACLs. The review rounds' refusals follow, as they need that guest.

// reviewLabel is the label of review's fork.
const reviewLabel = "ws-check-20-second"

// reviewFork makes a fork of review, reads its NIC's ACLs, and removes it with its subtree. The
// review rounds' refusals follow.
func reviewFork(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Must(t, "20 a fork of review is made",
		booting(inAt("review", "/usr/local/bin/fork", "--label", reviewLabel, "--", "true")...))
	name, err := hostFork(ctx, "review", reviewLabel)
	e2e.Fatal(t, err)
	e2e.Check(t, "20 the NIC of "+name+" holds ws-egress", egressACL(name))
	e2e.Fatal(t, e2e.Cmd{Args: []string{"incus", "exec", "review", "--", ws, "ubuntu", "guest", "fork", "remove", "--force",
		"--tree", reviewLabel}, Bound: boot}.Run(ctx).Exits(0))
	reviewRefusals(t)
}

// reviewRefusals holds the cases of the review rounds' commands, in main, which is no fork and
// takes no WS_REVIEW. The reviewer guest is review, by default, but the host holds no claude token
// before the secrets' cases, so no round runs here. Each command runs with no token on its
// standard input.
func reviewRefusals(t *testing.T) {
	t.Helper()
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
}

// egressACL is a case whose fork's NIC holds the guests' ACLs, as its parent's does.
func egressACL(name string) func(context.Context) error {
	return devices(name, "eth0", "security.acls", "ws-egress,ws-ingress")
}

// hostFork gives the name of the guest's fork of the label, from the host's list: name, parent,
// label, state and directory a line.
func hostFork(ctx context.Context, guest, label string) (string, error) {
	listed, err := text(ctx, ws, "ubuntu", "host", "forks", "list")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(listed) {
		if fields := strings.Fields(line); len(fields) > 2 && fields[1] == guest && fields[2] == label {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("the host lists no fork of %s labelled %s", guest, label)
}
