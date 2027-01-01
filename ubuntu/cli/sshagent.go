package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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
	return enginecli.Group("sshagent", "the sshagent role's commands: the host's ssh keys, and the guests' agents",
		sshAgentKeys(p, u), sshAgentServe(p, listeners))
}

func sshAgentKeys(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("keys", "make the host's keys and start each guest's agent",
		"It makes the host's key and each guest's of WS_INCUS_GUESTS once, sealed by the host's key and by "+
			"the TPM's too where there is one. A guest that the list lacks has its agent stopped, and its key stays.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return sshagent.Keys(p.Machine, u, v.Incus.GuestNames())
		})
}

// sshAgentServe returns ws ubuntu host sshagent serve, the agent that a key's service runs.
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
			return serveOnPassedSocket(c, listeners, *comment, a)
		},
	}
	comment = c.Flags().String("comment", "", "the key's name in the agent's list, as its .pub's comment")
	return c
}

// serveOnPassedSocket serves a on the one socket that systemd passes, until SIGTERM. Its log goes to
// c's stderr, each line with the guest's name.
func serveOnPassedSocket(c *cobra.Command, listeners func() ([]net.Listener, error), guest string, a sshagent.One) error {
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
	// x/crypto logs a refusal by the standard logger, with no guest. The agent's own line names it.
	log.SetOutput(io.Discard)
	return sshagent.Serve(ctx, ls[0], a, func(line string) { _, _ = fmt.Fprintf(stderr, "guest=%s %s\n", guest, line) })
}
