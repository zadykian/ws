package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/claude"
)

// claudeSession returns the command that starts claude, or resumes a fork's own conversation of
// the directory.
func claudeSession(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "session [-- ARG...]",
		Short: "start claude here, or resume this fork's conversation of the directory",
		Long: "It replaces itself by claude in this directory, with ARG... In a fork whose record holds the " +
			"directory's conversation it runs `claude --resume ID ARG...`, and else `claude ARG...`; a " +
			"--resume, -r, --continue, -c or --session-id of yours stands. In a fork it sets REX_AUTOSTART=0 " +
			"too. On a listed guest it runs claude plain. The pty and the exit code are claude's (" +
			claudeReadme + "#sessions-in-a-fork).",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			dir, err := filepath.EvalSymlinks(p.Pwd)
			if err != nil {
				dir = p.Pwd
			}
			l, err := claude.Start(p.Machine, claude.StartInput{Dir: dir, Path: p.Getenv("PATH"), Home: rootUser.Home, Args: args})
			if err != nil {
				return err
			}
			if l.Note != "" {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), l.Note)
			}
			return p.Machine.Exec(l.Bin, l.Args, l.Env)
		},
	}
	c.Flags().SetInterspersed(false)
	return c
}
