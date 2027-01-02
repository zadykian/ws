package host

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// collectorUnit is the host's collector, whose lines with a token's shape journald drops.
const collectorUnit = "otelcol-contrib.service"

// containersOTLP checks that Docker's containers reach the collector on the bridge's address
// (ubuntu/roles/otelcol/README.md#dockers-containers).
func containersOTLP(t *testing.T) {
	t.Helper()
	e2e.Script(t, "a container's OTLP reaches the collector on the bridge address", func(t *testing.T) {
		bridge, err := probe.Bridge(t.Context())
		e2e.Fatal(t, err)
		e2e.Check(t, "a container's OTLP/gRPC export reaches the collector", func(ctx context.Context) error {
			return probe.OTLPTaken(ctx, alpine, bridge)
		})
		e2e.Check(t, "the bridge address has no OTLP/HTTP port", func(ctx context.Context) error {
			return probe.OTLPHTTPShut(ctx, alpine, bridge)
		})
	})
}

// nodeExporter checks that the host's node_exporter came without its package of scripts. apt takes
// openipmi with that one, and openipmi's unit fails at each boot of a machine with no BMC.
func nodeExporter(t *testing.T) {
	t.Helper()
	e2e.Check(t, "node_exporter brought neither its scripts nor openipmi", func(ctx context.Context) error {
		list, err := text(ctx, "dpkg-query", "-W", "-f", "${db:Status-Status} ${Package}\\n")
		if err != nil {
			return err
		}
		lines := strings.Split(list, "\n")
		if !slices.Contains(lines, "installed prometheus-node-exporter") {
			return errors.New("dpkg lists no installed prometheus-node-exporter")
		}
		for _, name := range []string{"prometheus-node-exporter-collectors", "openipmi"} {
			if slices.Contains(lines, "installed "+name) {
				return fmt.Errorf("%s is installed, want it left out", name)
			}
		}
		return nil
	})
}

// collectorMemory checks the bounds that keep a burst from growing the collector into the guests' RAM.
func collectorMemory(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the collector holds 2 GiB and no swap", unitHolds(collectorUnit, "MemoryMax=2147483648", "MemorySwapMax=0"))
}

// collectorJournal checks that the host's journal keeps the collector's tokens out.
func collectorJournal(t *testing.T) {
	t.Helper()
	journalKept(t, "the host's journal keeps the collector's tokens out", collectorUnit)
}

// journalKept runs the journal's cases on unit under the Script name: journald forwards nothing, and
// drops the unit's lines with a token's shape.
func journalKept(t *testing.T, name, unit string) {
	t.Helper()
	e2e.Script(t, name, func(t *testing.T) {
		e2e.Check(t, "journald forwards nothing to rsyslog", probe.SyslogKeptOut)
		e2e.Check(t, "journald drops "+unit+"'s lines with a token's shape", func(ctx context.Context) error {
			return probe.JournalFilters(ctx, unit)
		})
	})
}
