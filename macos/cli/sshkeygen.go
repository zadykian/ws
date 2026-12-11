package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/sshkey"
)

func newSSHKeygenCmd(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "keygen NAME",
		Short: "make the key NAME in ~/.ssh by seward, or its .pub where the key alone is there",
		Long: "NAME must pass ws's rule for a key's name. Pass --store file on a virtual machine, which has " +
			"no Secure Enclave. seward's exit status is the command's.",
		Args: sshNameArg,
	}
	store := c.Flags().String("store", "", "seward's store for the key, enclave or file")
	c.RunE = func(c *cobra.Command, args []string) error {
		argv := []string{"keygen", args[0]}
		if c.Flags().Changed("store") {
			argv = append(argv, "--store", *store)
		}
		return execSeward(p, argv)
	}
	return c
}

// sshNameArg checks that a command takes one name that internal/sshkey allows.
func sshNameArg(c *cobra.Command, args []string) error {
	if err := cobra.ExactArgs(1)(c, args); err != nil {
		return err
	}
	return sshkey.Check(args[0])
}
