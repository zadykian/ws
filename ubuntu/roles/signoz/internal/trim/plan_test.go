package trim

import (
	"reflect"
	"testing"
)

const gib = 1 << 30

func day(s string) *string { return &s }

func row(db, table, id string, d *string, bytes int64) part {
	return part{Database: db, Table: table, PartitionID: id, Day: d, Bytes: bytes}
}

func TestPlanDropsNothingUnderTheMark(t *testing.T) {
	t.Parallel()
	rows := []part{row("signoz_logs", "logs_v2", "20261001-30-0", day("2026-10-01"), gib)}
	if got := planDrops(rows, "2026-11-30", gib, 2*gib, 2*gib); got.Days != nil || got.Over {
		t.Errorf("planDrops = %+v, want nothing", got)
	}
}

func TestPlanTakesWholeDaysOldestFirstUntilUnderTheMark(t *testing.T) {
	t.Parallel()
	rows := []part{
		row("signoz_logs", "logs_v2", "20261003-30-0", day("2026-10-03"), gib),
		row("signoz_traces", "signoz_index_v3", "20261001", day("2026-10-01"), gib),
		row("signoz_metrics", "samples_v4", "20261001", day("2026-10-01"), gib),
		row("signoz_logs", "logs_v2", "20261002-30-0", day("2026-10-02"), gib),
	}
	got := planDrops(rows, "2026-11-30", 4*gib, 2*gib, 2*gib)
	var days []string
	for _, d := range got.Days {
		days = append(days, d.Day)
	}
	// 4 GiB over a 2 GiB mark: October 1 holds two tables and brings it to 2.
	if want := []string{"2026-10-01"}; !reflect.DeepEqual(days, want) || len(got.Days[0].Parts) != 2 || got.Days[0].Bytes != 2*gib || got.Over {
		t.Errorf("planDrops = %+v, want %v whole", got, want)
	}
}

func TestPlanStartsAtTheMarkAndDropsToUnderIt(t *testing.T) {
	t.Parallel()
	rows := []part{
		row("signoz_logs", "logs_v2", "20261001-30-0", day("2026-10-01"), gib),
		row("signoz_logs", "logs_v2", "20261002-30-0", day("2026-10-02"), gib),
		row("signoz_logs", "logs_v2", "20261003-30-0", day("2026-10-03"), gib),
	}
	// Under the mark nothing goes, though the used bytes pass the size to drop to.
	if got := planDrops(rows, "2026-11-30", 9*gib, 9*gib+1, 8*gib); got.Days != nil || got.Over {
		t.Errorf("planDrops under the mark = %+v, want nothing", got)
	}
	// Over it, the days go until the rest is at most that size: 10, 9, then 8 GiB.
	if got := planDrops(rows, "2026-11-30", 10*gib, 9*gib+1, 8*gib); len(got.Days) != 2 || got.Over {
		t.Errorf("planDrops over the mark = %+v, want two days", got)
	}
	// With every past day gone and the rest between the two, the trim is not over the mark.
	if got := planDrops(rows[:1], "2026-11-30", 10*gib, 9*gib+1, 8*gib); len(got.Days) != 1 || got.Over {
		t.Errorf("planDrops with one day = %+v, want it gone and no failure", got)
	}
}

func TestPlanKeepsTodayAndWhatItMustNotDrop(t *testing.T) {
	t.Parallel()
	rows := []part{
		row("signoz_logs", "logs_v2", "20261130-30-0", day("2026-11-30"), 5*gib),
		row("signoz_metadata", "column_evolution_metadata", "20261001", day("2026-10-01"), gib),
		row("signoz_meter", "signoz_meter", "202610", nil, gib),
		row("signoz_analytics", "events", "20261001", day("2026-10-01"), gib),
		row("signoz_traces", "top_level_operations", "tuple()", nil, gib),
	}
	got := planDrops(rows, "2026-11-30", 9*gib, gib, gib)
	if got.Days != nil || !got.Over {
		t.Errorf("planDrops = %+v, want nothing to drop, over the mark", got)
	}
}

func TestPlanLeavesAPartitionWhoseIDDoesNotMatchItsDay(t *testing.T) {
	t.Parallel()
	rows := []part{
		row("signoz_traces", "signoz_index_v3", "20261002", day("2026-10-01"), gib),
		row("signoz_traces", "signoz_index_v3", "2026100", day("2026-10-01"), gib),
		row("signoz_traces", "signoz_index_v3", "20261001-x", day("2026-10-01"), gib),
		row("signoz_traces", "bad`name", "20261001", day("2026-10-01"), gib),
	}
	if got := planDrops(rows, "2026-11-30", 4*gib, 1, 1); got.Days != nil || !got.Over {
		t.Errorf("planDrops = %+v, want every row left alone", got)
	}
}

func TestPlanIsOverWhereEveryPastDayIsTaken(t *testing.T) {
	t.Parallel()
	rows := []part{
		row("signoz_logs", "logs_v2", "20261001-30-0", day("2026-10-01"), gib),
		row("signoz_logs", "logs_v2", "20261130-30-0", day("2026-11-30"), 3*gib),
	}
	got := planDrops(rows, "2026-11-30", 4*gib, 2*gib, 2*gib)
	if len(got.Days) != 1 || !got.Over {
		t.Errorf("planDrops = %+v, want one day taken and the plan over", got)
	}
}
