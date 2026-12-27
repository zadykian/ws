package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/internal/card"
	"github.com/zadykian/ws/macos/roles/git"
)

func newGitCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("git", "the commands of git's units", hasCmd("included",
		"say by the exit status whether the git config on stdin includes /etc/ws/gitconfig at its top",
		"It exits 0 where the text includes /etc/ws/gitconfig once, at its top, and 1 where it lacks the "+
			"include. It exits 2 where the include sits below the file's own settings or comes twice, which "+
			"it would then override, or where git cannot read the text.",
		func(c *cobra.Command, text []byte) (bool, error) { return git.Included(c.Context(), p.Machine, text) }),
		enginecli.Procedure("login", "log gh in to GitHub with ws's scopes, or give its login the scopes it lacks",
			"gh prints a one-time code and opens the browser, and the command waits for the login there. With no "+
				"terminal on standard input it fails, and --check reads the login alone.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				if p.Euid == 0 {
					return nil, errors.New("run it as yourself, not root")
				}
				return []resource.Resource{git.Login{M: p.Machine, Terminal: p.Console.IsTerminal()}}, nil
			}),
		newGitSignKeyCmd(p))
}

// newGitSignKeyCmd returns the command that keeps the cards' keys on GitHub.
func newGitSignKeyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Procedure("sign-key", "keep each card's key of WS_KEYS on GitHub among the signing keys of gh's login",
		"It adds each key that the account lacks, titled by the card's name, as GitHub verifies the Mac's "+
			"commits by these. It needs no card plugged in. It deletes no key.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			if p.Euid == 0 {
				return nil, errors.New("run it as yourself, not root")
			}
			cards, err := card.Read(p.Getenv)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{git.CardKeys{M: p.Machine, Cards: cards}}, nil
		})
}
