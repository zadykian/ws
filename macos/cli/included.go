package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/rexmod"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/git"
)

func newSSHIncludedCmd() *cobra.Command {
	return hasCmd("included",
		"say by the exit status whether the ssh config on stdin includes /etc/ws/ssh_config at its top",
		"It exits 0 where the Include of /etc/ws/ssh_config comes before any setting, and 1 where the text "+
			"lacks it. It exits 2 where the Include sits below a setting, which ssh would take first. "+
			"ssh's unit of the Include runs it.",
		func(_ *cobra.Command, text []byte) (bool, error) {
			place, line := sshcfg.IncludeAt(string(text), sshcfg.File)
			if place == sshcfg.Below {
				return false, fmt.Errorf("line %d of ~/.ssh/config is the Include of %s, below other settings, "+
					"which ssh would take first: move it to the top", line, sshcfg.File)
			}
			return place == sshcfg.First, nil
		})
}

func newGitCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("git", "the commands of git's units", hasCmd("included",
		"say by the exit status whether the git config on stdin includes /etc/ws/gitconfig at its top",
		"It reads the text as git does. It exits 0 where the text includes /etc/ws/gitconfig once, at its "+
			"top, and 1 where it lacks the include. It exits 2 where the include sits below the file's own "+
			"settings or comes twice, which it would then override, or where git cannot read the text. "+
			"git's unit of the include runs it.",
		func(c *cobra.Command, text []byte) (bool, error) { return git.Included(c.Context(), p.Machine, text) }))
}

func newRexCmd() *cobra.Command {
	return enginecli.Group("rex", "the commands of Rex's units", hasCmd("loaded",
		"say by the exit status whether the init.lua on stdin loads ws's Lua module at its top",
		"It exits 0 where "+rexmod.Line+" comes before any line of the user's, blank lines and comments "+
			"aside, and 1 where the text lacks it. It exits 2 where the line sits below a line of the user's "+
			"or comes twice, as ws's binds would then win over theirs. Rex's unit of the line runs it.",
		func(_ *cobra.Command, text []byte) (bool, error) { return rexmod.Loaded(string(text)) }))
}

// hasCmd returns a command that reads stdin and exits by holds: 0 where it holds, 1 where it does
// not, and 2 on an error.
func hasCmd(use, short, long string, holds func(*cobra.Command, []byte) (bool, error)) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Long: long, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			text, err := io.ReadAll(c.InOrStdin())
			if err != nil {
				return engine.ExitStatus{Code: 2, Err: err}
			}
			ok, err := holds(c, text)
			switch {
			case err != nil:
				return engine.ExitStatus{Code: 2, Err: err}
			case !ok:
				return engine.ExitStatus{Code: 1}
			}
			return nil
		}}
}
