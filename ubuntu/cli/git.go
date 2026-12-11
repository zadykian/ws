package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/values"
)

func newGitCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("git", "the git role's checks and procedures, which its units run",
		newGitCheckCmd(p), newGitIncludedCmd(p), newGitCommitMsgCmd(p), newGitPrePushCmd(p), newGitRoutesCmd(p),
		newGitClonesCmd(p))
}

// gitInputs reads what git's commands act on: the values and root's account. The servers file
// is the role's own to read.
func gitInputs(ctx context.Context, m effect.Machine) (values.Values, account.Account, error) {
	v, err := values.Load(m, guestVars)
	if err != nil {
		return v, account.Account{}, err
	}
	a, err := rootUser.Lookup(ctx, m)
	return v, a, err
}

func newGitCheckCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "refuse git's clones and servers that the role would act on, and note what shadows ws's settings",
		Long: "It fails where an entry of WS_GIT_CLONES holds a user name or a token in its URL, or where " +
			values.GitServersFile + " is refused. No message quotes a token or a repository. It warns of each " +
			"setting of ~/.gitconfig that shadows /etc/ws/gitconfig's, by its name, never its value.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, a, err := gitInputs(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			notes, err := git.Check(c.Context(), p.Machine, a, v)
			for _, n := range notes {
				_, _ = fmt.Fprintln(c.OutOrStdout(), "warning: "+n)
			}
			return err
		},
	}
}

func newGitIncludedCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "included",
		Short: "say by the exit status whether the git config on stdin includes /etc/ws/gitconfig at its top",
		Long: "It exits 0 where the text includes /etc/ws/gitconfig once, at its top, and 1 where it lacks the " +
			"include. It exits 2 where the include sits below the file's own settings or comes twice, which it " +
			"would then override, or where git cannot read the text.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			text, err := io.ReadAll(c.InOrStdin())
			if err != nil {
				return engine.ExitStatus{Code: 2, Err: err}
			}
			holds, err := git.Included(c.Context(), p.Machine, "~/.gitconfig", text)
			switch {
			case err != nil:
				return engine.ExitStatus{Code: 2, Err: err}
			case !holds:
				return engine.ExitStatus{Code: 1}
			}
			return nil
		},
	}
}

// gitProcedure returns a command of git's that settles the resources of rs, with --check.
func gitProcedure(p enginecli.Env, use, short, long string, rs func(values.Values, account.Account) resource.Resource) *cobra.Command {
	return procedure(use, short, long, func(ctx context.Context, _ effect.Out) ([]resource.Resource, error) {
		v, a, err := gitInputs(ctx, p.Machine)
		if err != nil {
			return nil, err
		}
		return []resource.Resource{rs(v, a)}, nil
	})
}

func newGitCommitMsgCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "commit-msg FILE",
		Short: "add the maintainer's co-author trailer to the commit message in FILE, once",
		Long: "git runs it as the commit-msg hook that /etc/ws/gitconfig names. It adds no trailer to an " +
			"empty message, so that git aborts the commit. Under GIT_EDITOR=:, a comment line counts as text.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return git.CommitMsg(c.Context(), p.Machine, args[0], p.Getenv("GIT_EDITOR") == ":")
		},
	}
}

func newGitPrePushCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "pre-push REMOTE URL",
		Short: "refuse a push whose new commits lack a good signature or the maintainer's trailer",
		Long: "git runs it as the pre-push hook that /etc/ws/gitconfig names, on the commits that no " +
			"remote-tracking ref holds. It refuses a commit whose signature is not good or not the committer's, " +
			"or that lacks the trailer where another author than the maintainer wrote it. It exits 1, and names " +
			"each refused commit by its short hash and its rule, never a key.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, _ []string) error {
			return git.PrePush(c.Context(), p.Machine, c.InOrStdin())
		},
	}
}

func newGitRoutesCmd(p enginecli.Env) *cobra.Command {
	return gitProcedure(p, "routes", "lead git's other servers of "+values.GitServersFile+" to the host's git proxy",
		"Each server of "+values.GitServersFile+" gets a url.insteadOf to the host's git proxy, which names "+
			"no token. Without the file, the routes go.",
		func(_ values.Values, a account.Account) resource.Resource {
			return git.Routes{M: p.Machine, A: a}
		})
}

func newGitClonesCmd(p enginecli.Env) *cobra.Command {
	return gitProcedure(p, "clones", "clone each repository of WS_GIT_CLONES whose dest is missing, as root",
		"A clone is made once and never pulled.",
		func(v values.Values, a account.Account) resource.Resource {
			return git.Clones{M: p.Machine, A: a, Clones: v.Git.Clones}
		})
}
