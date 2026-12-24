package client

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// gpgAgent checks that mise bootstrap left gpg's agent running, and that the LaunchAgent alone
// starts a dead one, which outlives the process that launchd ran.
func (m *mac) gpgAgent(t *testing.T) {
	ctx := t.Context()
	sock := m.home + "/.gnupg/S.gpg-agent.ssh"
	e2e.Error(t, serves(ctx, sock))
	e2e.Fatal(t, e2e.Run(ctx, "/opt/homebrew/bin/gpgconf", "--kill", "gpg-agent").Exits(0))
	e2e.Fatal(t, e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		if r := e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+sock, "ssh-add", "-L"); r.Code != 2 {
			return fmt.Errorf("ssh-add -L on %s exits %d: the ended agent still answers", sock, r.Code)
		}
		return nil
	}))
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
