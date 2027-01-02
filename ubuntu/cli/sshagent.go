package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os/signal"
	"path"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
	"github.com/zadykian/ws/ubuntu/values"
)

// newSSHAgentCmd returns ws ubuntu host sshagent: the sshagent role's commands. listeners gives
// the sockets that systemd passes, by activation's in a real run.
func newSSHAgentCmd(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("sshagent", "the sshagent role's commands: the host's ssh keys, and the guests' agents",
		sshAgentKeys(p), sshAgentServe(p, listeners))
}

func sshAgentKeys(p enginecli.Env) *cobra.Command {
	return procedure("keys", "make the host's ssh keys",
		"It makes the host's key and each guest's of WS_INCUS_GUESTS once, sealed by the host's key and by "+
			"the TPM's too where there is one. The key of a guest that the list lacks stays.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return sshagent.Keys(p.Machine, v.Incus.GuestNames()), nil
		})
}

func sshAgentServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "serve each guest its own key by an ssh agent, on systemd's sockets, whose paths name the guests",
		Long: "On a guest's socket, it lists the key of the credential sign-GUEST, which systemd opens from its " +
			"seal, and signs with it, until SIGTERM. It refuses to add, remove, lock or unlock a key, and the " +
			"journal's line of a refusal names the guest.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ls, err := listeners()
			if err != nil {
				return err
			}
			agents, err := guestAgents(p, ls)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			// x/crypto logs a refusal by the standard logger, with no guest. The agent's own line names it.
			log.SetOutput(io.Discard)
			return serveAgents(ctx, agents, c.ErrOrStderr())
		},
	}
}

// guestAgent is a guest's socket, and the agent of its key alone.
type guestAgent struct {
	caller
	key sshagent.One
}

// guestAgents gives each socket the agent of the guest that its path names. A guest with no
// credential fails it, as systemd passes each that the unit names.
func guestAgents(p enginecli.Env, ls []net.Listener) ([]guestAgent, error) {
	all, err := callers(ls, handles.SSHAgent.HostFile)
	if err != nil {
		return nil, err
	}
	dir := p.Getenv("CREDENTIALS_DIRECTORY")
	if dir == "" {
		return nil, errors.New("no CREDENTIALS_DIRECTORY: run it from its service unit")
	}
	var agents []guestAgent
	for _, c := range all {
		seal := sshagent.GuestKey(c.guest).Seal
		text, err := p.Machine.ReadFile(path.Join(dir, seal))
		if err != nil {
			return nil, err
		}
		key, err := sshagent.New(text, c.guest)
		clear(text)
		if err != nil {
			return nil, fmt.Errorf("the credential %s: %w", seal, err)
		}
		agents = append(agents, guestAgent{c, key})
	}
	return agents, nil
}

// serveAgents serves each agent on its socket until ctx ends or one fails, which ends them all: the
// service's next start takes every socket anew. Each line of the log names its guest.
func serveAgents(ctx context.Context, agents []guestAgent, stderr io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, len(agents))
	for _, a := range agents {
		name := "guest=" + a.guest
		go func() {
			err := sshagent.Serve(ctx, a, a.key, func(line string) { _, _ = fmt.Fprintln(stderr, name, line) })
			if err != nil {
				err = fmt.Errorf("%s: %w", name, err)
			}
			done <- err
		}()
	}
	var first error
	for range agents {
		first = cmp.Or(first, <-done)
		cancel()
	}
	return first
}
