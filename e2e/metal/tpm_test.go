package metal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// agent is the service of the guests' ssh agents, and mainSigns signs by main's key within main, as
	// its git does.
	agent     = "ws-ssh-agent.service"
	mainSigns = "incus exec main -- env SSH_AUTH_SOCK=" + mainSocket + " ssh-add -T /root/.ssh/ws-sign.pub"
	// mainSocket is main's end of its agent.
	mainSocket = "/var/lib/ws/handles/ssh-agent.sock"
)

// mainSignsFrom signs twice as main, where the service is in the state want before. An inactive one
// starts by the first request, through its socket. An active one is what a boot leaves.
func (m *machine) mainSignsFrom(want string) func(context.Context) error {
	return func(ctx context.Context) error {
		// After a reboot, main and the devices that lead to its agent come up last.
		if err := m.wait(ctx, readBound, 5*time.Second, m.does("incus exec main -- test -S "+mainSocket)); err != nil {
			return err
		}
		if state := m.on(ctx, m.left(e2e.Bound), "systemctl is-active "+agent+" || true"); state.Text() != want {
			return errors.Join(state.Exits(0), fmt.Errorf("%s is %q before its first request, want it %s", agent, state.Text(), want))
		}
		for _, request := range []string{"the first", "the next"} {
			if err := m.does(mainSigns)(ctx); err != nil {
				return fmt.Errorf("%s request: %w", request, err)
			}
		}
		return nil
	}
}
