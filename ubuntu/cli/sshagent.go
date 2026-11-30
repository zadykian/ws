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

// newSSHAgentCmd returns ws ubuntu host ssh-agent: the sshagent role's commands. listeners gives the sockets
// that systemd passes, by activation's in a real run.
func newSSHAgentCmd(p enginecli.Env, u effect.Units, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("ssh-agent", "the sshagent role's commands: the ssh agents of the host's keys",
		sshAgentKeys(p, u), sshAgentServe(p, listeners))
}

// sshAgentKeys returns ws ubuntu host ssh-agent keys, which the unit state/ssh-agent-keys runs.
func sshAgentKeys(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("keys", "make the host's keys and start each guest's agent",
		"It makes the host's key, "+sshagent.HostKey().Dir+"/deploy, and each guest's of WS_INCUS_GUESTS, "+
			values.SSHAgentKeyDir+"/guests/GUEST/sign, once: in the TPM where /dev/tpmrm0 is there, else sealed by "+
			"the host's key. A .pub alone is replaced, and a key of the other form fails, as its reset is the "+
			"runbook's. It sets each directory root:tss 0750, a .tpm 0640, a .cred 0600 and a .pub 0644.\n\n"+
			"It enables and starts ws-ssh-agent-host.socket and each guest's ws-ssh-agent@GUEST.socket, and stops and "+
			"disables the socket of a guest that the list lacks, whose key stays. A new key restarts its agent "+
			"where it runs, and so does a binary replaced under a running agent.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			var guests []string
			for _, g := range v.Incus.Guests {
				guests = append(guests, g.Name)
			}
			return sshagent.Keys(p.Machine, u, guests)
		})
}

// sshAgentServe returns ws ubuntu host ssh-agent serve, ws's own agent of a host with no TPM.
func sshAgentServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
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
			a, err := sshagent.New(key, *comment)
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
			return sshagent.Serve(ctx, ls[0], a, func(line string) { _, _ = fmt.Fprintln(stderr, line) })
		},
	}
	comment = c.Flags().String("comment", "", "the key's name in the agent's list, as its .pub's comment")
	return c
}
