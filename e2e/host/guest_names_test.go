package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 11. Each guest bears its own name, resolves one, and holds a host key of
// its own. The image's key would be the same in each.

// guestNames checks main and review, in the order of ws's list.
func guestNames(t *testing.T) {
	t.Helper()
	guests := []string{"main", "review"}
	for _, guest := range guests {
		e2e.Check(t, "11 "+guest+" is named "+guest, printing(guest, "incus", "exec", guest, "--", "hostname"))
		e2e.Check(t, "11 "+guest+" resolves a name", ran("incus", "exec", guest, "--", "getent", "hosts", "github.com"))
	}
	e2e.Check(t, "11 each guest has its own host key", func(ctx context.Context) error {
		held := map[string]string{}
		for _, guest := range guests {
			listed, err := text(ctx, "incus", "exec", guest, "--", "ssh-keygen", "-lf", "/etc/ssh/ssh_host_ed25519_key.pub")
			if err != nil {
				return err
			}
			fields := strings.Fields(listed)
			if len(fields) < 2 {
				return fmt.Errorf("ssh-keygen -lf printed no fingerprint in %s: %q", guest, listed)
			}
			if other, found := held[fields[1]]; found {
				return fmt.Errorf("%s and %s share one host key", other, guest)
			}
			held[fields[1]] = guest
		}
		return nil
	})
}
