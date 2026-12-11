package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/review"
)

// reviewPrune is the reviewer guest's cleanup, which its timer runs: the forks of merged and
// closed pull requests go.
func reviewPrune(p enginecli.Env, socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "prune",
		Short: "remove this guest's forks of review rounds whose pull request is merged or closed",
		Long: "It reads each fork's pull request from the fork's root, and asks GitHub for their states in one query. " +
			"A fork goes with its own forks, whatever work they hold, as its rounds' state is GitHub's. " +
			"A fork that the fork service holds busy stays for the next run, and a failed removal fails the command.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return review.Prune(c.Context(), p.Machine, roundForks{socket}, parseRoundPR, c.OutOrStdout(), c.ErrOrStderr())
		},
	}
}

// roundForks is the fork service at socket, as the cleanup takes it.
type roundForks struct{ socket string }

func (r roundForks) Rounds(ctx context.Context) ([]string, error) {
	forks, err := client.List(ctx, r.socket)
	if err != nil {
		return nil, err
	}
	return roundNames(forks), nil
}

// roundNames names the guest's own forks that review made, by their label. A fork's forks are
// none of the service's rounds.
func roundNames(forks []wire.Entry) []string {
	var names []string
	for _, f := range forks {
		if f.Depth == 1 && strings.HasPrefix(f.Label, wire.RoundPrefix) {
			names = append(names, f.Name)
		}
	}
	return names
}

func (r roundForks) Remove(ctx context.Context, name string) error {
	_, err := client.Remove(ctx, r.socket, wire.RemoveRequest{Name: name, Force: true, Tree: true})
	var e *client.Error
	if errors.As(err, &e) && e.ExitCode() == wire.ExitTempFail {
		return fmt.Errorf("%w: %w", review.ErrBusy, err)
	}
	return err
}

func parseRoundPR(s string) (review.PR, error) {
	pr, err := wire.ParsePR(s)
	return review.PR{Owner: pr.Owner, Repo: pr.Repo, Number: pr.Number}, err
}
