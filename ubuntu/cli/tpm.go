package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
)

// newTPMCmd returns ws ubuntu host tpm: the checks of the host's TPM.
func newTPMCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("tpm", "the checks of the host's TPM", &cobra.Command{
		Use:   "lockout",
		Short: "say the runbook's step where the TPM's lockoutAuth is unset",
		Long: "It reads lockoutAuthSet by tpm2_getcap properties-variable. Where it is 0, or the read fails, it " +
			"says the runbook's step and passes: a run goes on, as the keys stay whole until someone clears the TPM.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			text, err := p.Machine.Run(c.Context(), "tpm2_getcap", "properties-variable")
			set := false
			if err == nil {
				set, err = sshagent.LockoutSet(text)
			}
			if err != nil {
				_, _ = fmt.Fprintln(c.OutOrStdout(), "read the TPM's lockout: "+err.Error())
			}
			if !set {
				_, _ = fmt.Fprintln(c.OutOrStdout(), sshagent.LockoutStep)
			}
			return nil
		},
	})
}
