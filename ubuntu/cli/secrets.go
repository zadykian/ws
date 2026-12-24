package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

func newSecretsCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("secrets", "the secrets role's check of the secrets' files, which the secrets task runs",
		newSecretsInputsCmd(p))
}

func newSecretsInputsCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "inputs DIR HOSTNAME",
		Short: "check the secrets' files before fnox reads one, and print the inputs they hold",
		Long: "The host's secrets task runs it on the clone DIR before a key opens. It refuses a key that is no " +
			"value's, such as a lease, and any other file that fnox would load for HOSTNAME. It prints the inputs " +
			"of fnox.toml on a line, then those of the profile too, and names each other secret on standard error.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			in, err := secrets.ReadInputs(p.Machine, args[0], args[1], secretInputs)
			if err != nil {
				return err
			}
			for _, name := range in.Undeclared {
				if _, err := fmt.Fprintf(c.ErrOrStderr(), "%s is no input of this ws, so no command gets it\n", name); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "%s\n%s\n", strings.Join(in.Shared, ","), strings.Join(in.All, ","))
			return err
		},
	}
}
