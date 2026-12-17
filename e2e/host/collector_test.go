package host

import (
	"context"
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
		halt(t, err)
		e2e.Check(t, "a container's OTLP/gRPC export reaches the collector", func(ctx context.Context) error {
			return probe.OTLPTaken(ctx, alpine, bridge)
		})
		e2e.Check(t, "the bridge address has no OTLP/HTTP port", func(ctx context.Context) error {
			return probe.OTLPHTTPShut(ctx, alpine, bridge)
		})
	})
}

// collectorJournal checks that the host's journal keeps the collector's tokens out.
func collectorJournal(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the host's journal keeps the collector's tokens out", func(t *testing.T) {
		e2e.Check(t, "journald forwards nothing to rsyslog", probe.SyslogKeptOut)
		e2e.Check(t, "journald drops otelcol-contrib.service's lines with a token's shape", func(ctx context.Context) error {
			return probe.JournalFilters(ctx, collectorUnit)
		})
	})
}
