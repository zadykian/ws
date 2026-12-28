package trim

import (
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
)

func exec(q string) string {
	return "docker exec " + container + " clickhouse-client --query " + q
}

const (
	dropOct1 = "ALTER TABLE `signoz_logs`.`logs_v2` DROP PARTITION ID '20261001-30-0' SETTINGS max_partition_size_to_drop = 0"
	partsRow = `{"database":"signoz_logs","table":"logs_v2","partition_id":"20261001-30-0","day":"2026-10-01","bytes":"1073741824"}` + "\n" +
		`{"database":"signoz_logs","table":"logs_v2","partition_id":"20261130-30-0","day":"2026-11-30","bytes":"1073741824"}` + "\n"
)

const mount = "/var/lib/ws/signoz/clickhouse"

// volume makes m's ext4 volume size bytes large, used bytes of it full.
func volume(m *effecttest.Machine, size, used int64) {
	m.Results["findmnt -n -o FSTYPE --mountpoint "+mount] = effecttest.Result{Out: []byte("ext4\n")}
	m.Results["stat -f -c %S %b %f "+mount] = effecttest.Result{
		Out: []byte("4096 " + strconv.FormatInt(size/4096, 10) + " " + strconv.FormatInt((size-used)/4096, 10) + "\n")}
}

// clickhouse returns a machine whose ClickHouse runs and holds the rows, on a volume of 100 GiB
// that 2 GiB fill.
func clickhouse() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["docker "+queryRunning] = effecttest.Result{Out: []byte(container + "\n")}
	m.Results["docker "+queryStarting] = effecttest.Result{}
	volume(m, 100<<30, 2<<30)
	m.Results[exec(queryPending)] = effecttest.Result{Out: []byte("0\n")}
	m.Results[exec(queryMerging)] = effecttest.Result{Out: []byte("0\n")}
	m.Results[exec(queryToday)] = effecttest.Result{Out: []byte("2026-11-30\n")}
	m.Results[exec(queryParts)] = effecttest.Result{Out: []byte(partsRow)}
	m.Results[exec(dropOct1)] = effecttest.Result{}
	return m
}

func TestTrimDropsThePastDayOverTheMark(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	r := Trim{M: m, Mount: mount, MarkBytes: 1 << 30}
	// Two days of 1 GiB over a mark of 1 GiB leave one.
	p, err := r.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 || step.Headline(p.Changes[0]) != "drop 2026-10-01 from 1 tables, 1.0 GiB" {
		t.Fatalf("Plan = %v, %v, want the day of October 1", p, err)
	}
	if err := r.Apply(t.Context(), p); err != nil {
		t.Fatalf("Apply = %v", err)
	}
	if got := m.Calls[len(m.Calls)-1]; got != "root "+exec(dropOct1) {
		t.Errorf("last call = %q, want the drop", got)
	}
}

// The runner plans again right after an apply, and fails where that plan holds a change. The
// dropped day's files stay on the volume until ClickHouse removes them, but its parts move to those
// that await removal at once.
func TestTrimPlansNothingRightAfterItsDrop(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	m.After = map[string]map[string]effecttest.Result{exec(dropOct1): {
		exec(queryPending): {Out: []byte("1073741824\n")},
		exec(queryParts):   {Out: []byte(strings.SplitAfter(partsRow, "\n")[1])},
	}}
	r := Trim{M: m, Mount: mount, MarkBytes: 1 << 30}
	p, err := r.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("Plan = %v, %v, want the day dropped", p, err)
	}
	if err := r.Apply(t.Context(), p); err != nil {
		t.Fatalf("Apply = %v", err)
	}
	if p, err := r.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("Plan after the drop = %v, %v, want no change", p.Changes, err)
	}
}

func TestTrimRefusesPendingBytesThatAreNoSize(t *testing.T) {
	t.Parallel()
	for q, want := range map[string]string{queryPending: "awaiting removal", queryMerging: "merges"} {
		m := clickhouse()
		m.Results[exec(q)] = effecttest.Result{Out: []byte("many\n")}
		if _, err := (Trim{M: m, Mount: mount}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Plan = %v, want the bytes of the %s refused", err, want)
		}
	}
}

// A merge writes its new part beside the parts it merges, which stay until it ends. What it has
// written fills the volume and is no telemetry more: 9 GiB used, 1.5 of them a merge's, are under
// the mark of 8.
func TestTrimLeavesOutWhatAMergeHasWritten(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	volume(m, 10<<30, 9<<30)
	m.Results[exec(queryMerging)] = effecttest.Result{Out: []byte("1610612736\n")}
	if p, err := (Trim{M: m, Mount: mount}).Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("Plan = %v, %v, want no change while the merge runs", p.Changes, err)
	}
}

func TestTrimStartsAtTheMarkOfTheVolume(t *testing.T) {
	t.Parallel()
	// A volume of 10 GiB has its mark at 8 GiB.
	for used, changes := range map[int64]int{8 << 30: 0, 9 << 30: 1} {
		m := clickhouse()
		volume(m, 10<<30, used)
		p, err := (Trim{M: m, Mount: mount}).Plan(t.Context())
		if err != nil || len(p.Changes) != changes {
			t.Errorf("%d GiB used: Plan = %v, %v, want %d changes", used>>30, p.Changes, err, changes)
		}
	}
}

func TestTrimFailsWhereTodayAlonePassesTheMark(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	r := Trim{M: m, Mount: mount, MarkBytes: 1}
	p, err := r.Plan(t.Context())
	if err != nil || len(p.Changes) != 2 {
		t.Fatalf("Plan = %v, %v, want the drop and the failure", p, err)
	}
	err = r.Apply(t.Context(), p)
	if err == nil || !strings.Contains(err.Error(), "passes the mark of 1 bytes with today's data and the tables the trim never drops") {
		t.Errorf("Apply = %v, want it to fail over the mark", err)
	}
	if m.Calls[len(m.Calls)-1] != "root "+exec(dropOct1) {
		t.Error("the drop must come before the failure")
	}
}

func TestTrimPlansNothingWhereClickHouseIsDown(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["docker "+queryRunning] = effecttest.Result{}
	p, err := (Trim{M: m, Mount: mount, MarkBytes: 1}).Plan(t.Context())
	if err != nil || len(p.Changes) != 0 || len(m.Calls) != 1 {
		t.Errorf("Plan = %v, %v after %v, want nothing, asked of Docker alone", p, err, m.Calls)
	}
}

func TestTrimPlansNothingWhileClickHouseStarts(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["docker "+queryRunning] = effecttest.Result{Out: []byte(container + "\n")}
	m.Results["docker "+queryStarting] = effecttest.Result{Out: []byte(container + "\n")}
	p, err := (Trim{M: m, Mount: mount, MarkBytes: 1}).Plan(t.Context())
	if err != nil || len(p.Changes) != 0 || len(m.Calls) != 2 {
		t.Errorf("Plan = %v, %v after %v, want nothing, and no query of a ClickHouse that starts", p, err, m.Calls)
	}
}

func TestTrimRefusesWhereNoExt4IsMountedAtTheVolume(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	m.Results["findmnt -n -o FSTYPE --mountpoint "+mount] = effecttest.Result{Out: []byte("overlay\n")}
	if _, err := (Trim{M: m, Mount: mount}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "no ext4 mount") {
		t.Errorf("Plan = %v, want the missing volume refused", err)
	}
}

func TestTrimRefusesSizesThatAreNone(t *testing.T) {
	t.Parallel()
	m := clickhouse()
	m.Results["stat -f -c %S %b %f "+mount] = effecttest.Result{Out: []byte("4096 0 0\n")}
	if _, err := (Trim{M: m, Mount: mount}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "no sizes") {
		t.Errorf("Plan = %v, want the sizes refused", err)
	}
}
