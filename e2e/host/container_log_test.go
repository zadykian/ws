package host

import (
	"context"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 9. A container of a guest's or a fork's sends a log record to the bridge's
// address, which leads to the host's collector. It reaches SigNoz under the name that it gives.

const (
	// logBound bounds the wait for the record in SigNoz, which the host's collector batches.
	logBound = time.Minute
	// logStep is how often the wait asks SigNoz.
	logStep = 5 * time.Second
)

// containerExport is a container's script that runs its arguments, a curl of grpcExport's.
const containerExport = `apk add -q --no-cache curl; exec "$@"`

// containerLog sends a record from a container in the guest or the fork where, whose resource holds a
// name of its own. Then it seeks the record in SigNoz under that name, with the guests' mark.
func containerLog(t *testing.T, where string) {
	t.Helper()
	mark := hex.EncodeToString(randomBytes(4))
	body, name := "ws-check-"+mark, "ws-container-"+mark
	e2e.Check(t, "9 a log record of a container in "+where+" is taken at the bridge address on 4317", func(ctx context.Context) error {
		bridge, err := text(ctx, on(where, "docker", "network", "inspect", "-f", "{{(index .IPAM.Config 0).Gateway}}", "bridge")...)
		if err != nil {
			return err
		}
		args := append([]string{"docker", "run", "--rm", "-i", alpine, "sh", "-ec", containerExport, "sh"},
			grpcExport(bridge+":4317", otlpLogs)...)
		return exportTaken(ctx, e2e.Cmd{Args: on(where, args...), Bound: pullBound},
			otlpRequest(attribute("host.name", textValue(name)), logRecord(body, time.Now())))
	})
	e2e.Check(t, "9 SigNoz shows the record of "+where+" as a guest's, under the container's own name", func(ctx context.Context) error {
		query := "SELECT count() FROM " + signozLogs + " WHERE body = '" + body + "' AND resources_string['host.name'] = '" +
			name + "' AND resources_string['ws.source'] = 'guest'"
		return e2e.Poll(ctx, logBound, logStep, func(ctx context.Context) error {
			got, err := text(ctx, clickhouse(query)...)
			if err != nil {
				return err
			}
			if n, err := strconv.Atoi(got); err != nil || n != 1 {
				return fmt.Errorf("SigNoz holds %q records of %s under %s, marked as a guest's", got, body, name)
			}
			return nil
		})
	})
}
