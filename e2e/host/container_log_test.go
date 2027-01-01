package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 9. A container of main's sends a log record to the bridge's collector.
// It reaches SigNoz under main's name, which main's collector sets.

const (
	// logBound bounds the wait for the record in SigNoz, which main's collector batches.
	logBound = time.Minute
	// logStep is how often the wait asks SigNoz.
	logStep = 5 * time.Second
)

// containerExport is a container's script that runs its arguments, a curl of grpcExport's.
const containerExport = `apk add -q --no-cache curl; exec "$@"`

// containerLog sends a record whose body holds a token from a container of main's, then seeks it
// in SigNoz under main's name.
func containerLog(t *testing.T) {
	t.Helper()
	raw := make([]byte, 4)
	_, err := rand.Read(raw)
	e2e.Fatal(t, err)
	body := "ws-check-" + hex.EncodeToString(raw)
	e2e.Check(t, "9 a container's log record is taken at the bridge address on 4317", func(ctx context.Context) error {
		bridge, err := text(ctx, inMain("docker", "network", "inspect", "-f", "{{(index .IPAM.Config 0).Gateway}}", "bridge")...)
		if err != nil {
			return err
		}
		args := append([]string{"docker", "run", "--rm", "-i", alpine, "sh", "-ec", containerExport, "sh"},
			grpcExport(bridge+":4317", otlpLogs)...)
		return exportTaken(ctx, e2e.Cmd{Args: inMain(args...), Bound: pullBound}, otlpRequest(nil, logRecord(body, time.Now())))
	})
	e2e.Check(t, "9 SigNoz shows the record under host.name main", func(ctx context.Context) error {
		query := "SELECT count() FROM signoz_logs.distributed_logs_v2 WHERE body = '" + body +
			"' AND resources_string['host.name'] = 'main'"
		return e2e.Poll(ctx, logBound, logStep, func(ctx context.Context) error {
			got, err := text(ctx, clickhouse(query)...)
			if err != nil {
				return err
			}
			if n, err := strconv.Atoi(got); err != nil || n != 1 {
				return fmt.Errorf("SigNoz holds %q records of %s under main", got, body)
			}
			return nil
		})
	})
}
