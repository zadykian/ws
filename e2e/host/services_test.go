package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// ciServices checks what the host serves main once main runs: its Docker volume, the host's apt
// cache, the fork service, and the registry's mirrors and build cache. See
// .github/workflows/README.md#the-host-job.
func ciServices(t *testing.T) {
	t.Helper()
	e2e.Script(t, "main's Docker volume holds Docker's data and no snapshot", dockerVolume)
	e2e.Script(t, "the host's apt cache serves main", aptCache)
	forkService(t)
	reviewFork(t)
	e2e.Script(t, "the host's mirrors serve main's second pull", mirrors)
	e2e.Script(t, "main pushes a build cache to the host's registry and reads it back", buildCache)
	pressure(t)
}

// listeners gives the addresses that listen on the TCP port, as ss lists them, a blank between two.
func listeners(ctx context.Context, port int) (string, error) {
	r := e2e.Run(ctx, "ss", "-Hltn", fmt.Sprintf("sport = :%d", port))
	if err := r.Exits(0); err != nil {
		return "", err
	}
	var addresses []string
	for line := range strings.Lines(r.Stdout) {
		if fields := strings.Fields(line); len(fields) > 3 {
			addresses = append(addresses, fields[3])
		}
	}
	return strings.Join(addresses, " "), nil
}

// listening is a case whose TCP port listens on want alone.
func listening(port int, want string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := listeners(ctx, port)
		if err != nil {
			return err
		}
		if err := e2e.Equal(got, want); err != nil {
			return fmt.Errorf("the addresses of port %d: %w", port, err)
		}
		return nil
	}
}
