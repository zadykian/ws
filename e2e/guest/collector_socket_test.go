package guest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 9 in the guest: the collector takes OTLP on its socket alone, which
// none but its own user opens.

// collectorSocket checks that nothing listens on the collector's old port, and the socket's owner
// and mode.
func collectorSocket(t *testing.T) {
	t.Helper()
	e2e.Check(t, "9 nothing in this guest listens on 14317", func(ctx context.Context) error {
		listed, err := text(ctx, "ss", "-Hltn")
		if err != nil {
			return err
		}
		for line := range strings.Lines(listed) {
			if fields := strings.Fields(line); len(fields) > 3 && strings.HasSuffix(fields[3], ":14317") {
				return fmt.Errorf("%s listens", fields[3])
			}
		}
		return nil
	})
	e2e.Check(t, "9 the collector's socket is its own, mode 600",
		printing("otelcol-contrib 600", "stat", "-c", "%U %a", "/var/lib/ws/handles/otlp.sock"))
}
