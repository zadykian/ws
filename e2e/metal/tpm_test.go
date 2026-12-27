package metal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// stopAgents ends the two agents, so that the next request to each starts it. It stops each once, as
// five starts in two minutes trip their limit.
const stopAgents = "systemctl stop ws-ssh-agent-host.service ws-ssh-agent@main.service"

// hostSigns signs by the host's key, and mainSigns by main's within main, as its git does.
const (
	hostSigns = "SSH_AUTH_SOCK=/run/ws/ssh-agent-host.sock ssh-add -T /var/lib/ws/keys/host/deploy.pub"
	mainSigns = "incus exec main -- env SSH_AUTH_SOCK=" + mainSocket + " ssh-add -T /root/.ssh/ws-sign.pub"
	// mainSocket is main's end of its agent.
	mainSocket = "/var/lib/ws/handles/ssh-agent.sock"
)

// signsFirst signs twice, first by the request that starts the service. It asks no third time, as a
// service that already runs proves nothing of its start.
func (m *machine) signsFirst(service, sign string) func(context.Context) error {
	return func(ctx context.Context) error {
		// After a reboot, main and the devices that lead to its agents come up last.
		if err := m.wait(ctx, readBound, 5*time.Second, m.does("incus exec main -- test -S "+mainSocket)); err != nil {
			return err
		}
		if state := m.on(ctx, m.left(e2e.Bound), "systemctl is-active "+service+" || true"); state.Text() != "inactive" {
			return errors.Join(state.Exits(0), fmt.Errorf("%s is %q before its first request, want it inactive", service, state.Text()))
		}
		for _, request := range []string{"the first", "the next"} {
			if err := m.does(sign)(ctx); err != nil {
				return fmt.Errorf("%s request: %w", request, err)
			}
		}
		return nil
	}
}
