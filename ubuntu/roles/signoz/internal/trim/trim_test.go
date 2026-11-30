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

// clickhouse returns a machine whose ClickHouse runs, holds the rows and has a disk of 100 GiB.
func clickhouse() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["docker "+queryRunning] = effecttest.Result{Out: []byte(container + "\n")}
	m.Results[exec(queryDisk)] = effecttest.Result{Out: []byte(strconv.FormatInt(100<<30, 10) + "\n")}
	m.Results[exec(queryToday)] = effecttest.Result{Out: []byte("2026-11-30\n")}
	m.Results[exec(queryParts)] = effecttest.Result{Out: []byte(partsRow)}
	m.Results[exec(dropOct1)] = effecttest.Result{}
	return m
}

func TestTrimDropsThePastDayOverTheCap(t *testing.T) {
	m := clickhouse()
	r := Trim{M: m, CapGiB: 512, CapDiskPercent: 1}
	// 1% of 100 GiB is 1 GiB: two days of 1 GiB leave one.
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

func TestTrimTakesTheSmallerOfTheGiBAndThePercent(t *testing.T) {
	m := clickhouse()
	for _, tc := range []struct {
		gib, percent int
		changes      int
	}{{1, 100, 1}, {512, 1, 1}, {512, 25, 0}, {1, 25, 1}} {
		p, err := (Trim{M: m, CapGiB: tc.gib, CapDiskPercent: tc.percent}).Plan(t.Context())
		if err != nil || len(p.Changes) != tc.changes {
			t.Errorf("%d GiB, %d%%: Plan = %v, %v, want %d changes", tc.gib, tc.percent, p.Changes, err, tc.changes)
		}
	}
}

func TestTrimFailsWhereTodayAlonePassesTheCap(t *testing.T) {
	m := clickhouse()
	r := Trim{M: m, CapBytes: 1}
	p, err := r.Plan(t.Context())
	if err != nil || len(p.Changes) != 2 {
		t.Fatalf("Plan = %v, %v, want the drop and the failure", p, err)
	}
	err = r.Apply(t.Context(), p)
	if err == nil || !strings.Contains(err.Error(), "passes the cap of 1 bytes with today's data alone") {
		t.Errorf("Apply = %v, want it to fail over the cap", err)
	}
	if m.Calls[len(m.Calls)-1] != "root "+exec(dropOct1) {
		t.Error("the drop must come before the failure")
	}
}

func TestTrimPlansNothingWhereClickHouseIsDown(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["docker "+queryRunning] = effecttest.Result{}
	p, err := (Trim{M: m, CapBytes: 1}).Plan(t.Context())
	if err != nil || len(p.Changes) != 0 || len(m.Calls) != 1 {
		t.Errorf("Plan = %v, %v after %v, want nothing, asked of Docker alone", p, err, m.Calls)
	}
}

func TestTrimRefusesADiskThatIsNoSize(t *testing.T) {
	m := clickhouse()
	m.Results[exec(queryDisk)] = effecttest.Result{Out: []byte("0\n")}
	if _, err := (Trim{M: m, CapGiB: 1, CapDiskPercent: 1}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "is no size") {
		t.Errorf("Plan = %v, want the disk's total refused", err)
	}
}
