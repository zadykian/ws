package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/signal"
	"path"
	"regexp"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
	"github.com/zadykian/ws/ubuntu/values"
)

// credentialName is the form of a credential's name, a file of the service's own directory.
var credentialName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// newSSHAgentCmd returns ws ubuntu host sshagent: the sshagent role's commands. listeners gives
// the sockets that systemd passes, by activation's in a real run.
func newSSHAgentCmd(p enginecli.Env, u effect.Units, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("sshagent", "the sshagent role's commands: the ssh agents of the host's keys",
		sshAgentKeys(p, u), sshAgentServe(p, listeners), sshAgentServeTPM(listeners))
}

func sshAgentKeys(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("keys", "make the host's keys and start each guest's agent",
		"It makes the host's key and each guest's of WS_INCUS_GUESTS once, in the TPM where there is one, else "+
			"sealed by the host's key. A key of the other form fails, as its reset is the runbook's. A guest that "+
			"the list lacks has its agent stopped, and its key stays.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return sshagent.Keys(p.Machine, u, v.Incus.GuestNames())
		})
}

// sshAgentServe returns ws ubuntu host sshagent serve, ws's own agent of a host with no TPM.
func sshAgentServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	comment := new(string)
	c := &cobra.Command{
		Use:   "serve NAME",
		Short: "serve the key of the credential NAME by an ssh agent on the socket that systemd passes",
		Long: "It serves the key of the credential NAME, which systemd opens from its seal, on the socket that " +
			"systemd passes, until SIGTERM. It lists the key and signs with it, and refuses to add, remove, lock " +
			"or unlock a key.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			if !credentialName.MatchString(name) {
				return fmt.Errorf("the credential %q is not of the form %s", name, credentialName)
			}
			dir := p.Getenv("CREDENTIALS_DIRECTORY")
			if dir == "" {
				return errors.New("no CREDENTIALS_DIRECTORY: run it from its service unit")
			}
			key, err := p.Machine.ReadFile(path.Join(dir, name))
			if err != nil {
				return err
			}
			a, err := sshagent.New(key, *comment)
			clear(key)
			if err != nil {
				return fmt.Errorf("the credential %s: %w", name, err)
			}
			return onPassedSocket(c, listeners, func(ctx context.Context, l net.Listener, log func(string)) error {
				return sshagent.Serve(ctx, l, a, log)
			})
		},
	}
	comment = c.Flags().String("comment", "", "the key's name in the agent's list, as its .pub's comment")
	return c
}

// sshAgentServeTPM returns ws ubuntu host sshagent serve-tpm, ws's own agent of a host with a TPM.
func sshAgentServeTPM(listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve-tpm DIR",
		Short: "serve the TPM's key of the directory DIR by an ssh agent on the socket that systemd passes",
		Long: "It serves the key of DIR, which the TPM holds, on the socket that systemd passes, until SIGTERM. " +
			"ssh-tpm-agent signs behind it, and it takes the first request once ssh-tpm-agent lists the key. It " +
			"refuses to add, remove, lock or unlock a key.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return onPassedSocket(c, listeners, func(ctx context.Context, l net.Listener, log func(string)) error {
				return sshagent.ServeTPM(ctx, l, args[0], c.ErrOrStderr(), log)
			})
		},
	}
}

// onPassedSocket runs serve on the one socket that systemd passes, until SIGTERM. Its log goes to
// c's stderr.
func onPassedSocket(c *cobra.Command, listeners func() ([]net.Listener, error), serve func(context.Context, net.Listener, func(string)) error) error {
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
	return serve(ctx, ls[0], func(line string) { _, _ = fmt.Fprintln(stderr, line) })
}
