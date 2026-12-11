package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/review"
)

// newReviewCmd returns ws ubuntu guest review: the rounds of the reviewer [R].
func newReviewCmd(p enginecli.Env, socket string) *cobra.Command {
	return enginecli.Group("review", "the reviewer's rounds of a pull request, in forks of the reviewer guest", reviewRun(p),
		reviewPrune(p, socket), reviewRound(p, socket))
}

// reviewRun is the fork command of a round, which the host's fork service runs in the pull
// request's fork of the reviewer guest. Its exit codes are review's.
func reviewRun(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:    "run OWNER/REPO#N",
		Short:  "run a round of the reviewer on the pull request, in this fork of the reviewer guest",
		Hidden: true,
		Long: "The host's fork service runs it, with claude's token as the first line of its standard input. " +
			"It exits 0 where a round posted, or one at this head did, and 1 after three failed tries. " +
			"It exits 64 on a bad call, 65 on a refused pull request, and 75 on claude's usage limit.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pr, err := wire.ParsePR(args[0])
			if err != nil {
				return engine.ExitStatus{Code: review.ExitUsage, Err: err}
			}
			code := review.Round(c.Context(), p.Machine, c.InOrStdin(), c.OutOrStdout(), c.ErrOrStderr(),
				review.PR{Owner: pr.Owner, Repo: pr.Repo, Number: pr.Number}, review.Defaults(os.Environ()))
			if code != review.ExitPosted {
				return engine.ExitStatus{Code: code}
			}
			return nil
		},
	}
}
