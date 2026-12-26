package client

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// waiting bounds each wait for gpg's agent to answer or to end.
const waiting = 30 * time.Second

// gpgAgent checks that the Match of ws's ssh file starts a dead gpg agent, and that the LaunchAgent
// does too, whose agent outlives the process that launchd ran. No case shows that the bootstrap
// left an agent, as ssh -G runs the Match, in the facts' probe too.
func (m *mac) gpgAgent(t *testing.T) {
	ctx := t.Context()
	sock := m.home + "/.gnupg/S.gpg-agent.ssh"
	e2e.Fatal(t, endGPGAgent(ctx, sock))
	e2e.Error(t, e2e.Run(ctx, "ssh", "-T", "-G", "host.srv").Exits(0))
	if err := serves(ctx, sock); err != nil {
		e2e.Error(t, fmt.Errorf("ssh's Match left the agent dead: %w", err))
	}

	e2e.Fatal(t, endGPGAgent(ctx, sock))
	service := "gui/" + strconv.Itoa(os.Getuid()) + "/dev.mise.gpg-agent"
	e2e.Fatal(t, e2e.Run(ctx, "launchctl", "kickstart", service).Exits(0))
	e2e.Error(t, serves(ctx, sock))
	e2e.Error(t, e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		if r := e2e.Run(ctx, "launchctl", "print", service); !strings.Contains(r.Stdout, "state = not running") {
			return fmt.Errorf("launchd still runs %s: %s", service, r.Text())
		}
		return nil
	}))
	if err := serves(ctx, sock); err != nil {
		e2e.Error(t, fmt.Errorf("the agent ended with launchd's own process: %w", err))
	}
}

// pinward checks gpg's pinentry, root's copy of mise's: asked as gpg's agent asks it, it must answer
// with the lock's version. The runner has no Secure Enclave and no card, so no case proves a stored PIN.
func (m *mac) pinward(t *testing.T) {
	const program = "/usr/local/bin/pinward"
	m.misesCopy(t, "pinward", program)
	pin, err := locked(locks, "github:zadykian/pinward")
	e2e.Error(t, err)
	r := e2e.Cmd{Args: []string{program}, Stdin: strings.NewReader("GETINFO version\nBYE\n")}.Run(t.Context())
	if err := r.Exits(0); err != nil {
		e2e.Error(t, err)
	} else if !lineIn(r.Stdout, "D "+pin) {
		e2e.Error(t, fmt.Errorf("%s answers GETINFO version with %q; want the line %q", program, r.Text(), "D "+pin))
	}
}

// endGPGAgent ends gpg's agent, and waits until none answers on sock.
func endGPGAgent(ctx context.Context, sock string) error {
	if err := e2e.Run(ctx, "/opt/homebrew/bin/gpgconf", "--kill", "gpg-agent").Exits(0); err != nil {
		return err
	}
	return e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		if r := e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+sock, "ssh-add", "-L"); r.Code != 2 {
			return fmt.Errorf("ssh-add -L on %s exits %d: the ended agent still answers", sock, r.Code)
		}
		return nil
	})
}

// serves waits for the agent's socket to answer ssh-add -L with 0 or 1. Exit 2 says that no agent
// answered, and 1 that it holds no key.
func serves(ctx context.Context, sock string) error {
	return e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		r := e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+sock, "ssh-add", "-L")
		if r.Code == 0 || r.Code == 1 {
			return nil
		}
		return fmt.Errorf("ssh-add -L on %s exits %d: no agent answers", sock, r.Code)
	})
}
