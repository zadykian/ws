package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/internal/ghcli"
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
		newGitKeyCmd(p, "auth-key", "ws-auth", ghcli.Auth, "root on a server takes these at its first boot"),
		newGitKeyCmd(p, "sign-key", "ws-sign", ghcli.Signing, "GitHub verifies the Mac's commits by these"))
}

// newGitKeyCmd returns the command that keeps seward's key name on GitHub as a key of kind k.
func newGitKeyCmd(p enginecli.Env, use, name string, k ghcli.Kind, why string) *cobra.Command {
	return enginecli.Procedure(use, "keep ~/.ssh/"+name+".pub on GitHub among the "+k.Name+"s of gh's login",
		"It adds the key where the account lacks it, as "+why+". Its title is the Mac's LocalHostName, "+name+
			" and hardware ID. Each "+k.Name+" of that title with another key is seward's old one, which the "+
			"command replaces: it deletes no key of another title or kind.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			if p.Euid == 0 {
				return nil, errors.New("run it as yourself, not root")
			}
			home, err := userHome(p)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{git.Key{M: p.Machine, Kind: k, Home: home, Name: name}}, nil
		})
}
