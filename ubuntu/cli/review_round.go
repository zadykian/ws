package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// reviewRound asks the host's fork service for a round of [R] and holds until [R] posted it. The
// service runs the round past this call, so a call that leaves loses none.
func reviewRound(p enginecli.Env, socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "round PR",
		Short: "ask the reviewer for a round of the pull request, and print the round once posted",
		Long: "PR is OWNER/REPO#N, or N in the repository that gh finds in the current directory. It prints the " +
			"round's verdict, its text and its open threads, and a call at a head whose round runs or was posted " +
			"takes that round. Exits: 0 posted, 1 failed, 64 bad call, 65 refused, 69 no reviewer or service, 75 " +
			"a limit, busy fork or dropped call, 77 in the reviewer or its forks.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			ctx, stop := enginecli.UntilSignal(c.Context())
			defer stop()
			pr, err := roundPR(ctx, p.Machine, args[0])
			if err != nil {
				return engine.ExitStatus{Code: wire.ExitUsage, Err: err}
			}
			var reply wire.ReviewReply
			err = client.Call(ctx, socket, wire.OpReview, wire.ReviewRequest{PR: pr.String()}, &reply, c.ErrOrStderr())
			if err == nil {
				_, _ = io.WriteString(c.OutOrStdout(), reply.Out)
			}
			return commandExit(ctx, reply.Exit, roundError(err))
		},
	}
}

// roundError gives a call that reached no round a code that the skill acts on. A call that the
// service dropped exits 75, as a second call joins the round, and one that no service answers 69.
func roundError(err error) error {
	switch {
	case errors.Is(err, client.ErrNoAnswer):
		return engine.ExitStatus{Code: wire.ExitTempFail, Err: err}
	case errors.Is(err, client.ErrNoHandle), errors.Is(err, client.ErrNoService):
		return engine.ExitStatus{Code: wire.ExitUnavailable, Err: err}
	}
	return err
}

// prNumber is a pull request's number alone, which the repository of the current directory takes.
var prNumber = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

// roundPR reads arg as OWNER/REPO#N, or as N in the repository that gh finds in the current
// directory.
func roundPR(ctx context.Context, m effect.Machine, arg string) (wire.PR, error) {
	if !prNumber.MatchString(arg) {
		return wire.ParsePR(arg)
	}
	out, err := m.Run(ctx, "gh", "repo", "view", "--json", "nameWithOwner", "--jq", ".nameWithOwner")
	if err != nil {
		return wire.PR{}, fmt.Errorf("pull request %s takes the current directory's repository, which gh does not find: %w", arg, err)
	}
	return wire.ParsePR(strings.TrimSpace(string(out)) + "#" + arg)
}
