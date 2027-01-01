package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/values"
)

// valuesChecked is the line of a pass.
const valuesChecked = "ws values: checked"

func newValuesCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("values", "check the Mac's values", newValuesCheckCmd(p, server))
}

func newValuesCheckCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "check each server's values.yml, and name each bad or missing key",
		Long: "It reads each server's values.yml in $WS_SERVERS, else in /etc/ws/servers. It exits 1 where " +
			"a key is bad or missing, and names each with its file; else it prints one line.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("values check takes no --server")
			}
			if err := checkValues(p); err != nil {
				return err
			}
			_, err := fmt.Fprintln(c.OutOrStdout(), valuesChecked)
			return err
		},
	}
}

// checkValues refuses a bad or missing key in any server's file, naming each. Setup and the servers
// commands run it before mise, which may write files of its own before a unit reads a value.
func checkValues(p enginecli.Env) error {
	return values.Check(p.Machine, values.ServersDir(p.Getenv, p.Pwd))
}
