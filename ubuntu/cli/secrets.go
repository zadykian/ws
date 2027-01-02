package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/ikeward"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
	"github.com/zadykian/ws/ubuntu/values"
)

func newSecretsCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("secrets", "the secrets role's check of the secrets' file and its list of the empty inputs, "+
		"which the secrets task runs", newSecretsEmptyCmd(p), newSecretsInputsCmd(p))
}

func newSecretsInputsCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "inputs DIR",
		Short: "check the secrets' fnox.toml before fnox reads it, and print the inputs it holds and lacks",
		Long: "The host's secrets task runs it on the clone DIR before the fleet key opens. It refuses a key that is no " +
			"value's, such as a lease, and any other file that fnox would load. It prints the inputs that the " +
			"file holds on a line and those it lacks on a second, and names each other secret on standard error.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			in, err := secrets.ReadInputs(p.Machine, args[0], secretInputs)
			if err != nil {
				return err
			}
			for _, name := range in.Undeclared {
				if _, err := fmt.Fprintf(c.ErrOrStderr(), "fnox.toml: %q is no input of this ws, so no command gets it\n", name); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "%s\n%s\n", strings.Join(in.Declared, ","), strings.Join(in.Missing, ","))
			return err
		},
	}
}

func newSecretsEmptyCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "empty",
		Short: "print the name of each secret input that the run holds empty",
		Long: "The host's secrets task runs it under the inputs, and it prints no value. It leaves the VPN's " +
			"inputs out where the host's WS_VPN_ENABLED is not true, as nothing of the host waits for them.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			h, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			names, err := emptyInputs(p.TaskEnv(secretsTask), h.Ikeward.VPN)
			if err != nil {
				return err
			}
			for _, name := range names {
				if _, err := fmt.Fprintln(c.OutOrStdout(), name); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// emptyInputs returns the secret inputs that lookup holds empty, the VPN's where vpn is true alone. A
// blank value counts, as the tailnet's step and the VPN's trim theirs.
func emptyInputs(lookup func(string) (string, bool), vpn bool) ([]string, error) {
	var names []string
	for _, name := range secretInputs {
		value, set := lookup(name)
		if !set {
			return nil, fmt.Errorf("the run sets no %s: the host's secrets task alone runs this command", name)
		}
		if strings.TrimSpace(value) == "" && (vpn || !slices.Contains(ikeward.Inputs, name)) {
			names = append(names, name)
		}
	}
	return names, nil
}
