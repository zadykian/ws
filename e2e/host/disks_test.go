package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// disks checks the disks role after the guests' cases (ubuntu/roles/disks/README.md). The runner is a
// virtual machine, so smartd's unit skips itself, and the guests were made in this job, so each is
// under two days old.
func disks(t *testing.T) {
	t.Helper()
	e2e.Check(t, "smartd's unit skips itself on the runner, a virtual machine",
		printing("no", "systemctl", "show", "-P", "ConditionResult", "smartmontools.service"))
	e2e.Check(t, "smartd sends each warning by ws's hook", func(context.Context) error {
		return fileHolds("/etc/smartd.conf", "-M exec /usr/local/sbin/ws-smartd-notify")
	})
	e2e.Check(t, "ws-smartd-notify is root's, at 0755", printing("root 755", "stat", "-c", "%U %a", "/usr/local/sbin/ws-smartd-notify"))
	e2e.Check(t, "disks smart passes with the skip's note", readSays("smart", "smartd's unit is skipped, as on a virtual machine"))
	e2e.Check(t, "disks space passes, the root's floor read from the values", readSays("space",
		"/ keeps [0-9]+% free, at least WS_DISKS_ROOT_FREE_PERCENT's 5%", "space: each keeps its floor"))
	e2e.Check(t, "disks snapshots passes, as the guests are new", readSays("snapshots",
		"snapshots: the list's 2 guests each hold a fresh one"))
	e2e.Check(t, "zpool reads the pool healthy", holds(regexp.MustCompile(`^`+regexp.QuoteMeta("pool 'ws' is healthy")+`$`),
		"zpool", "status", "-x", "ws"))
	e2e.Check(t, "cron runs, which starts the pool's scrub", printing("active", "systemctl", "is-active", "cron.service"))
	e2e.Check(t, "zfsutils-linux scrubs by its cron file", func(context.Context) error {
		return fileHolds("/etc/cron.d/zfsutils-linux", "/usr/lib/zfs-linux/scrub")
	})
}

// readSays is a case whose read of ws ubuntu host disks passes and prints a line whole that each
// pattern matches, as an extended regexp.
func readSays(read string, patterns ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		out, err := text(ctx, ws, "ubuntu", "host", "disks", read)
		if err != nil {
			return err
		}
		for _, pattern := range patterns {
			whole := regexp.MustCompile(`^(?:` + pattern + `)$`)
			found := false
			for line := range strings.Lines(out) {
				found = found || whole.MatchString(strings.TrimSuffix(line, "\n"))
			}
			if !found {
				return fmt.Errorf("ws ubuntu host disks %s printed no line that %s matches whole, but %q", read, pattern, out)
			}
		}
		return nil
	}
}
