package metal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// mainAgent is the service of main's agent, and mainSigns signs by its key within main, as its
	// git does.
	mainAgent = "ws-ssh-agent@main.service"
	mainSigns = "incus exec main -- env SSH_AUTH_SOCK=" + mainSocket + " ssh-add -T /root/.ssh/ws-sign.pub"
	// mainSocket is main's end of its agent.
	mainSocket = "/var/lib/ws/handles/ssh-agent.sock"
)

// mainSignsFirst signs twice, first by the request that starts main's agent. It asks no third time, as
// a service that already runs proves nothing of its start.
func (m *machine) mainSignsFirst(ctx context.Context) error {
	// After a reboot, main and the devices that lead to its agents come up last.
	if err := m.wait(ctx, readBound, 5*time.Second, m.does("incus exec main -- test -S "+mainSocket)); err != nil {
		return err
	}
	if state := m.on(ctx, m.left(e2e.Bound), "systemctl is-active "+mainAgent+" || true"); state.Text() != "inactive" {
		return errors.Join(state.Exits(0), fmt.Errorf("%s is %q before its first request, want it inactive", mainAgent, state.Text()))
	}
	for _, request := range []string{"the first", "the next"} {
		if err := m.does(mainSigns)(ctx); err != nil {
			return fmt.Errorf("%s request: %w", request, err)
		}
	}
	return nil
}
