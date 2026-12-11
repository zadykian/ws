package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
)

func newSSHRemoveCmd(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "remove NAME",
		Short: "delete the key NAME and its .pub by seward, which asks first",
		Long: "NAME must pass ws's rule for a key's name. seward asks at the terminal before it deletes, and " +
			"refuses with no terminal and no --yes. seward's exit status is the command's.",
		Args: sshNameArg,
	}
	yes := c.Flags().Bool("yes", false, "delete without asking")
	c.RunE = func(_ *cobra.Command, args []string) error {
		argv := []string{"remove", args[0]}
		if *yes {
			argv = append(argv, "--yes")
		}
		return execSeward(p, argv)
	}
	return c
}
