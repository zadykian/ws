package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// cloudInitBound bounds the wait for main's cloud-init, as the shell's timeout 300 did.
	cloudInitBound = 300 * time.Second
	// metricBound bounds the wait for main's metric: its collector sends each minute.
	metricBound = 2 * time.Minute
	// metricStep is how often the wait asks SigNoz.
	metricStep = 5 * time.Second
	// mib is a mebibyte, in bytes.
	mib = 1 << 20
)

// launched checks the guest main as Incus launched it.
func launched(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the guest is launched and runs", holds(regexp.MustCompile(`^RUNNING$`),
		"incus", "list", "main", "--format", "csv", "-c", "s"))
	e2e.Check(t, "the guest's root volume holds a quarter of the pool as refquota and refreservation", quarter)
	e2e.Check(t, "the guest takes the profile ws and its NIC's port", func(ctx context.Context) error {
		if err := holds(regexp.MustCompile(`^\s*- ws$`), "incus", "config", "show", "main")(ctx); err != nil {
			return err
		}
		return deviceIs(ctx, "main", "eth0", "host_name", "ws-main")
	})
	// The profile takes /dev/incus away, and cloud-init still finds its seed. main started after the
	// first run's edit of the profile.
	e2e.Check(t, "the guest has no /dev/incus", ran(inMain("test", "!", "-e", "/dev/incus")...))
	e2e.Check(t, "the guest's cloud-init finishes from its seed", seeded)
}

// quarter holds where main's root volume takes a quarter of the pool.
func quarter(ctx context.Context) error {
	return poolShare(ctx, 25, "ws/containers/main")
}

// poolShare holds where the dataset takes the percent of the pool, in whole MiB, as both its
// refquota and its refreservation.
func poolShare(ctx context.Context, percent int64, dataset string) error {
	size, err := text(ctx, "zpool", "list", "-Hp", "-o", "size", "ws")
	if err != nil {
		return err
	}
	pool, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return fmt.Errorf("the pool's size: %w", err)
	}
	want := strconv.FormatInt(pool*percent/100/mib*mib, 10)
	return prints(ctx, want+"\n"+want, "zfs", "get", "-Hp", "-o", "value", "refquota,refreservation", dataset)
}

// seeded holds where main's cloud-init says done. Its exit is not read, as the shell's pipe
// into grep did not read it: cloud-init exits 2 where it finished with an error it recovered from.
func seeded(ctx context.Context) error {
	r := e2e.Cmd{Args: inMain("cloud-init", "status", "--wait"), Bound: cloudInitBound}.Run(ctx)
	for line := range strings.Lines(r.Stdout) {
		if strings.TrimSuffix(line, "\n") == "status: done" {
			return nil
		}
	}
	if err := r.Exits(0); err != nil {
		return err
	}
	return fmt.Errorf("cloud-init printed no line status: done, but %q", r.Stdout)
}

// otlpExport is the guest's script that sends an empty OTLP export to its socket and prints the
// reply's headers.
const otlpExport = `printf "\0\0\0\0\0" | curl --silent --show-error --max-time 10 --http2-prior-knowledge \
    --unix-socket /var/lib/ws/handles/otlp.sock --header "content-type: application/grpc" \
    --header "te: trailers" --data-binary @- --dump-header - --output /dev/null \
    http://localhost/opentelemetry.proto.collector.logs.v1.LogsService/Export`

// reaches checks main's id, its proxies, and what reaches the host's collector from it.
func reaches(t *testing.T) {
	t.Helper()
	// The guest's proxy to the host's collector runs as the guest's id, the first. It carries an
	// empty OTLP export from the guest's socket to the collector's receiver of the guests.
	e2e.Check(t, "the guest holds the first id, and its proxy runs as it", func(ctx context.Context) error {
		if err := prints(ctx, "900001", "incus", "config", "get", "main", "user.ws.uid"); err != nil {
			return err
		}
		return deviceIs(ctx, "main", "otlp", "security.uid", "900001", "security.gid", "900001")
	})
	e2e.Check(t, "the guest's forkproxy runs as its id", ran("pgrep", "-u", "900001", "-f", "forkproxy"))
	e2e.Check(t, "the guest's OTLP export reaches the host's collector through its socket", holds(
		regexp.MustCompile(`(?i)^grpc-status: 0[[:space:]]*$`), inMain("sh", "-ec", otlpExport)...))
	// main's collector sends its metrics each minute through the host's, which keeps main's name.
	e2e.Check(t, "a metric of main's reaches SigNoz under main's name", func(ctx context.Context) error {
		return e2e.Poll(ctx, metricBound, metricStep, mainMetric)
	})
	containerLog(t)
}

// mainMetric holds where SigNoz holds a metric under main's name.
func mainMetric(ctx context.Context) error {
	r := e2e.Run(ctx, "docker", "exec", "signoz-telemetrystore-clickhouse-0-0", "clickhouse-client", "--query",
		"SELECT count() FROM signoz_metrics.distributed_time_series_v4 WHERE resource_attrs['host.name'] = 'main'")
	if err := r.Exits(0); err != nil {
		return err
	}
	if n, err := strconv.Atoi(r.Text()); err != nil || n <= 0 {
		return fmt.Errorf("SigNoz holds no metric of main's: %q", r.Text())
	}
	return nil
}

// vpnFiles are the resolver's file of the VPN and eth0's route for every other name.
const vpnFiles = "test -e /etc/systemd/resolved.conf.d/ws-vpn.conf || " +
	"test -e /etc/systemd/network/10-netplan-eth0.network.d/ws-vpn.conf"

// values checks the guests' values as the host pushed them.
func values(t *testing.T) {
	t.Helper()
	// main's copy is its own file, less the document's start, and then the host's WS_KEYS and its
	// switch of the upgrades.
	own, err := os.ReadFile("/etc/ws/guests/main/values.yml")
	e2e.Fatal(t, err)
	key, err := os.ReadFile(rootKeysFile)
	e2e.Fatal(t, err)
	want := strings.TrimPrefix(string(own), "---\n") + "WS_KEYS:\n  - name: ci\n    key: " + strings.TrimSpace(string(key)) +
		"\nWS_NIGHTLY_UPGRADES_ENABLED: false"
	e2e.Check(t, "the guest holds its values, as the host pushed them", printing(want, inMain("cat", valuesFile)...))
	e2e.Check(t, "review's copy of its values takes WS_REVIEW", holds(
		regexp.MustCompile(`^WS_REVIEW: \{\}$`), "incus", "exec", "review", "--", "cat", valuesFile))
	// The runner's VPN is off, so main's copy holds no resolver of the VPN. main then writes neither
	// the resolver's file nor eth0's route for every other name.
	e2e.Check(t, "the guest holds no resolver of the VPN", exits(1, inMain("sh", "-c", vpnFiles)...))
}
