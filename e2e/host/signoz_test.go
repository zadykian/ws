package host

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// clickhouseName is SigNoz's ClickHouse, whose client the cases query.
	clickhouseName = "signoz-telemetrystore-clickhouse-0-0"
	// ingesterName is SigNoz's collector, which takes the telemetry over OTLP.
	ingesterName = "signoz-ingester-1"
	// ingesterBound bounds the wait for the collector's healthcheck, which runs every 30 s.
	ingesterBound = 3 * time.Minute
	// trimBound bounds a run of ws's trim, which drops whole partitions.
	trimBound = 5 * time.Minute
	// serverName is SigNoz's server, whose container bears its service's name.
	serverName = "signoz-signoz-0"
	// soundBound bounds the wait for ws to find each container sound. One that Docker restarted
	// counts as a fault for 5 minutes.
	soundBound = 6 * time.Minute
)

// clickhouse gives the arguments that run the query in SigNoz's ClickHouse.
func clickhouse(query string) []string {
	return []string{"docker", "exec", clickhouseName, "clickhouse-client", "--query", query}
}

// trim gives the arguments of ws's trim of SigNoz.
func trim(args ...string) []string {
	return append([]string{ws, "ubuntu", "host", "signoz", "trim"}, args...)
}

// failsSaying holds where the command fails and prints text, on stdout or stderr. A command that
// fails for another reason proves nothing, so its exit alone is not enough.
func failsSaying(ctx context.Context, cmd e2e.Cmd, text string) error {
	cmd.Show = io.Discard
	r := cmd.Run(ctx)
	if r.Code < 0 {
		return r.Exits(1)
	}
	if r.Code == 0 || !strings.Contains(r.Stdout, text) {
		return fmt.Errorf("%s exited %d and printed %q, want a failure that prints %q",
			strings.Join(cmd.Args, " "), r.Code, r.Stdout, text)
	}
	return nil
}

// parts gives how many active partitions of traces, logs and metrics have a day that passes where.
// A partition's day is the date that its key starts with.
func parts(ctx context.Context, where string) (int, error) {
	n, err := text(ctx, clickhouse(`SELECT count() FROM system.parts WHERE active
        AND database IN ('signoz_traces', 'signoz_logs', 'signoz_metrics')
        AND toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) `+where)...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(n)
}

// partsAre is a case that holds where the partitions whose day passes where are many, or none.
func partsAre(where string, many bool) func(context.Context) error {
	return func(ctx context.Context) error {
		n, err := parts(ctx, where)
		if err != nil {
			return err
		}
		if many != (n > 0) {
			return fmt.Errorf("the active partitions of a day %s: got %d", where, n)
		}
		return nil
	}
}

// signozIngester waits until Docker reads SigNoz's collector as healthy, which its check does once the
// OTLP port takes a connection (ubuntu/roles/signoz/casting.yaml).
func signozIngester(t *testing.T) {
	t.Helper()
	e2e.Check(t, "Docker reads SigNoz's collector as healthy", func(ctx context.Context) error {
		return e2e.Poll(ctx, ingesterBound, 5*time.Second,
			printing("healthy", "docker", "inspect", "-f", "{{.State.Health.Status}}", ingesterName))
	})
}

// signozStopped checks that ws unit active names a container of SigNoz's that someone stopped, and
// passes once it runs again (ubuntu/roles/doctor/README.md#the-checks). No unit of systemd fails
// meanwhile. The doctor's cases come after it, so it leaves each container running.
func signozStopped(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	active := e2e.Cmd{Args: []string{ws, "unit", "active"}, Dir: "/opt/ws/ubuntu/host"}
	e2e.Fatal(t, e2e.Run(ctx, "docker", "stop", serverName).Exits(0))
	e2e.Check(t, "ws unit active names SigNoz's stopped server", func(ctx context.Context) error {
		r := active.Run(ctx)
		if err := r.Exits(1); err != nil {
			return err
		}
		if want := "signoz: " + serverName + " is not running"; !slices.Contains(strings.Split(r.Stdout, "\n"), want) {
			return fmt.Errorf("ws unit active printed %q, want the line %q", r.Stdout, want)
		}
		return nil
	})
	e2e.Fatal(t, e2e.Run(ctx, "docker", "start", serverName).Exits(0))
	e2e.Check(t, "ws unit active passes once SigNoz's server runs again", func(ctx context.Context) error {
		return e2e.Poll(ctx, soundBound, 5*time.Second, func(ctx context.Context) error { return active.Run(ctx).Exits(0) })
	})
}

// signozTrim checks that ws's trim keeps SigNoz's telemetry under its mark, oldest days first
// (ubuntu/roles/signoz/README.md#the-trim). The probe's log is three days old, in a partition of
// its own day.
func signozTrim(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the trim keeps SigNoz's telemetry under the mark", func(t *testing.T) {
		ctx := t.Context()
		e2e.Fatal(t, e2e.Run(ctx, clickhouse(`INSERT INTO signoz_logs.logs_v2 (ts_bucket_start, timestamp, body)
    SELECT intDiv(toUnixTimestamp(now() - INTERVAL 3 DAY), 1800) * 1800,
        toUnixTimestamp64Nano(now64(9) - INTERVAL 3 DAY), 'ws trim probe'`)...).Exits(0))
		e2e.Check(t, "an active partition of the probe's day holds it", partsAre("= today() - 3", true))
		// A mark of one byte is under any day. --mark-bytes puts it in place of the volume's.
		day, err := text(ctx, clickhouse("SELECT toString(today() - 3)")...)
		e2e.Fatal(t, err)
		e2e.Check(t, "a check with a mark of one byte finds the probe's day due", func(ctx context.Context) error {
			return failsSaying(ctx, e2e.Cmd{Args: trim("--check", "--mark-bytes", "1"), Bound: trimBound}, "drop "+day)
		})
		e2e.Check(t, "the check dropped nothing", partsAre("= today() - 3", true))
		// The trim drops the probe's day, then fails, as today's data alone passes the mark.
		_ = e2e.Cmd{Args: trim("--mark-bytes", "1"), Bound: trimBound, Show: os.Stdout}.Run(ctx)
		// The check asks for the probe's day alone, as the collector may write a past day again at any
		// time. A week's series go under the day that the week starts on.
		e2e.Check(t, "the probe's day is gone", partsAre("= today() - 3", false))
		e2e.Check(t, "today's partitions stay", partsAre("= today()", true))
		e2e.Check(t, "a check with the volume's mark finds nothing due", func(ctx context.Context) error {
			return e2e.Cmd{Args: trim("--check"), Bound: trimBound}.Run(ctx).Exits(0)
		})
		e2e.Check(t, "the timer runs", ran("systemctl", "is-active", "--quiet", "ws-signoz-trim.timer"))
		// systemd shows a calendar in its normalized form, which is *:0/10's here.
		e2e.Check(t, "the timer runs every ten minutes", holds(regexp.MustCompile(regexp.QuoteMeta("OnCalendar=*-*-* *:00/10:00")),
			"systemctl", "show", "-p", "TimersCalendar", "ws-signoz-trim.timer"))
	})
}
