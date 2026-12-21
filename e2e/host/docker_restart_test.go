package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 7. Docker's restart rewrites its own rules of the firewall. It must leave
// the host's forwarding, its bridge and ws's tables as they were.

const (
	// dockerStop bounds Docker's restart, which stops each container first.
	dockerStop = 3 * time.Minute
	// dockerBack bounds the wait for the containers that ran before Docker's restart, SigNoz's
	// among them, to run again.
	dockerBack = 5 * time.Minute
)

// dockerRestart restarts Docker, waits for its containers, then checks what the guests' network
// needs.
func dockerRestart(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	back, err := restarting(ctx)
	e2e.Fatal(t, err)
	e2e.Fatal(t, loud(ctx, dockerStop, "systemctl", "restart", "docker.service"))
	e2e.Fatal(t, e2e.Poll(ctx, dockerBack, 5*time.Second, func(ctx context.Context) error {
		return runAgain(ctx, back)
	}))
	e2e.Check(t, "7 no br_netfilter is loaded", func(ctx context.Context) error {
		if err := lacks(regexp.MustCompile(`^br_netfilter`), "lsmod")(ctx); err != nil {
			return err
		}
		if _, err := os.Stat("/proc/sys/net/bridge"); err == nil {
			return fmt.Errorf("/proc/sys/net/bridge stands, as br_netfilter made it")
		}
		return nil
	})
	e2e.Check(t, "7 IPv4 forwards", printing("1", "sysctl", "-n", "net.ipv4.ip_forward"))
	e2e.Check(t, "7 the guests' way out is loaded", ran("nft", "list", "table", "ip", "ws_guest_out"))
	e2e.Check(t, "7 the bridge is up", holds(regexp.MustCompile(` UP `), "ip", "-br", "link", "show", "incusbr0"))
	e2e.Check(t, "7 the table of the tailnet's ports is loaded", ran("nft", "list", "table", "ip", "ws_caddy"))
}

// restarting gives the IDs of the containers that run and that Docker starts again at its restart,
// by their restart policy.
func restarting(ctx context.Context) ([]string, error) {
	running, err := text(ctx, "docker", "ps", "-q", "--no-trunc")
	if err != nil || running == "" {
		return nil, err
	}
	policies, err := text(ctx, append([]string{"docker", "inspect", "-f", "{{.Id}} {{.HostConfig.RestartPolicy.Name}}"},
		strings.Fields(running)...)...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for line := range strings.Lines(policies) {
		if id, policy, _ := strings.Cut(strings.TrimSpace(line), " "); policy != "" && policy != "no" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// runAgain holds where each container of ids runs.
func runAgain(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	states, err := text(ctx, append([]string{"docker", "inspect", "-f", "{{.Name}} {{.State.Running}}"}, ids...)...)
	if err != nil {
		return err
	}
	for line := range strings.Lines(states) {
		if name, state, _ := strings.Cut(strings.TrimSpace(line), " "); state != "true" {
			return fmt.Errorf("the container %s does not run again", name)
		}
	}
	return nil
}
