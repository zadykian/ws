package cli

import (
	"errors"
	"fmt"
	"net"
	"os/signal"
	"path"
	"regexp"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/agent"
)

// credentialName is the form of a credential's name, a file of the service's own directory.
var credentialName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// newAgentCmd returns ws ubuntu host agent: the agent role's commands. listeners gives the sockets
// that systemd passes, by activation's in a real run.
func newAgentCmd(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("agent", "the agent role's commands: the ssh agents of the host's keys",
		agentServe(p, listeners))
}

// agentServe returns ws ubuntu host agent serve, ws's own agent of a host with no TPM.
func agentServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	comment := new(string)
	c := &cobra.Command{
		Use:   "serve NAME",
		Short: "serve the key of the credential NAME by an ssh agent on the socket that systemd passes",
		Long: "It reads the private key from the file NAME of $CREDENTIALS_DIRECTORY, which systemd opens from the " +
			"seal by LoadCredentialEncrypted=, and serves it on the one socket that systemd passes, until SIGTERM. " +
			"It lists the key and signs with it, and refuses to add, remove, lock or unlock a key.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			if !credentialName.MatchString(name) {
				return fmt.Errorf("the credential %q is not of the form %s", name, credentialName)
			}
			dir := p.Getenv("CREDENTIALS_DIRECTORY")
			if dir == "" {
				return errors.New("no CREDENTIALS_DIRECTORY: systemd gives it to a service with LoadCredentialEncrypted=")
			}
			key, err := p.Machine.ReadFile(path.Join(dir, name))
			if err != nil {
				return err
			}
			a, err := agent.New(key, *comment)
			clear(key)
			if err != nil {
				return fmt.Errorf("the credential %s: %w", name, err)
			}
			ls, err := listeners()
			if err != nil {
				return err
			}
			if len(ls) != 1 || ls[0] == nil {
				return fmt.Errorf("systemd passed %d sockets, want one: run it from its socket unit", len(ls))
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			stderr := c.ErrOrStderr()
			return agent.Serve(ctx, ls[0], a, func(line string) { _, _ = fmt.Fprintln(stderr, line) })
		},
	}
	comment = c.Flags().String("comment", "", "the key's name in the agent's list, as its .pub's comment")
	return c
}
