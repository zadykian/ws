package host

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// largeRecords is how many records of largeBody bytes largeRequest sends at once. Together they pass
	// the 4 MiB of a request that SigNoz's collector takes.
	largeRecords = 80
	largeBody    = 60_000
)

// largeRequest sends one request over 4 MiB from main. The host's collector takes it, and cuts it into
// batches that SigNoz takes, with no record lost (ubuntu/roles/otelcol/files/config.yaml.tmpl).
func largeRequest(t *testing.T) {
	t.Helper()
	mark := "ws-large-" + hex.EncodeToString(randomBytes(4))
	e2e.Check(t, "the host's collector takes main's request over 4 MiB", func(ctx context.Context) error {
		return post(ctx, "main", otlpLogs, otlpRequest(nil, largeLogs(mark, time.Now())...))
	})
	e2e.Check(t, "SigNoz holds each record of main's request over 4 MiB", func(ctx context.Context) error {
		return stored(ctx, "the request's records", fmt.Sprintf("SELECT uniqExact(body) FROM %s WHERE startsWith(body, '%s-') AND length(body) = %d",
			signozLogs, mark, largeBody), fmt.Sprint(largeRecords))
	})
}

// largeLogs gives largeRecords log records, each a body of its own of largeBody bytes that starts with
// the mark.
func largeLogs(mark string, at time.Time) [][]byte {
	records := make([][]byte, largeRecords)
	for i := range records {
		start := fmt.Sprintf("%s-%d ", mark, i)
		records[i] = logRecord(start+strings.Repeat("x", largeBody-len(start)), at)
	}
	return records
}
