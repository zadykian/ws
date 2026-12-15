package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/values"
)

// valuesChecked is the line of a pass. The frame's file holds it, and so does its fallback for a
// run with no ws yet, so the next plan finds the file unchanged.
const valuesChecked = "ws values: checked"

func newValuesCheckCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "check each server's values.yml and the Mac's, and name each bad or missing key",
		Long: "It reads each server's values.yml in $WS_SERVERS, else in /etc/ws/servers, and the Mac's own " +
			"/etc/ws/values.yml. It exits 1 where a key is bad or missing, and names each with its file; else it " +
			"prints one line.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("values check takes no --server")
			}
			if err := values.Check(p.Machine, values.ServersDir(p.Getenv, p.Pwd)); err != nil {
				return err
			}
			_, err := fmt.Fprintln(c.OutOrStdout(), valuesChecked)
			return err
		},
	}
}
