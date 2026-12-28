package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const clickhouseExec = "docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "

// trimProcess returns a machine whose ClickHouse runs and holds a day older than today's, and
// today's.
func trimProcess() func(args ...string) (int, string) {
	env := rootProcess()
	m := env.Machine.(*effecttest.Machine)
	m.Results["docker container ls --filter name=^signoz-telemetrystore-clickhouse-0-0$ --filter status=running --format {{.Names}}"] =
		effecttest.Result{Out: []byte("signoz-telemetrystore-clickhouse-0-0\n")}
	m.Results["docker container ls --filter name=^signoz-telemetrystore-clickhouse-0-0$ --filter health=starting --format {{.Names}}"] =
		effecttest.Result{}
	m.Results["findmnt -n -o FSTYPE --mountpoint /var/lib/ws/signoz/clickhouse"] = effecttest.Result{Out: []byte("ext4\n")}
	m.Results["stat -f -c %S %b %f /var/lib/ws/signoz/clickhouse"] = effecttest.Result{Out: []byte("4096 26214400 26214000\n")}
	m.Results[clickhouseExec+"SELECT toString(sum(bytes_on_disk)) FROM system.parts WHERE NOT active"] = effecttest.Result{Out: []byte("0\n")}
	m.Results[clickhouseExec+"SELECT toString(toUInt64(sum(progress * total_size_bytes_compressed))) FROM system.merges"] = effecttest.Result{Out: []byte("0\n")}
	m.Results[clickhouseExec+"SELECT toString(today())"] = effecttest.Result{Out: []byte("2026-11-30\n")}
	m.Results[clickhouseExec+"SELECT database, table, partition_id, "+
		"toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) AS day, toString(sum(bytes_on_disk)) AS bytes "+
		"FROM system.parts WHERE active AND startsWith(database, 'signoz_') "+
		"GROUP BY database, table, partition_id, partition FORMAT JSONEachRow"] = effecttest.Result{Out: []byte(
		`{"database":"signoz_logs","table":"logs_v2","partition_id":"20261001-30-0","day":"2026-10-01","bytes":"1000"}` + "\n" +
			`{"database":"signoz_logs","table":"logs_v2","partition_id":"20261130-30-0","day":"2026-11-30","bytes":"1000"}` + "\n")}
	return func(args ...string) (int, string) {
		status, _, stderr := runWs(env, "", append([]string{"ubuntu", "host", "signoz", "trim"}, args...)...)
		return status, stderr
	}
}

func TestSignozTrimCheckPassesUnderTheMark(t *testing.T) {
	t.Parallel()
	run := trimProcess()
	if status, stderr := run("--check"); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr = %q; want nothing to do under the volume's mark", status, stderr)
	}
}

func TestSignozTrimCheckFailsWhereTheMarkBytesAreUnder(t *testing.T) {
	t.Parallel()
	run := trimProcess()
	status, stderr := run("--check", "--mark-bytes", "1")
	want := "ws ubuntu host signoz trim: signoz trim: drop 2026-10-01 from 1 tables, 0.0 GiB\n" +
		"ws ubuntu host signoz trim: signoz trim: the telemetry passes the mark of 1 bytes with today's data and the tables the trim never drops\n" +
		"ws ubuntu host signoz trim: changes are due\n"
	if status != 1 || stderr != want {
		t.Errorf("status = %d, stderr = %q, want %q", status, stderr, want)
	}
}
