// Package trim keeps the size of SigNoz's telemetry under a cap, by dropping the oldest days from
// ClickHouse.
package trim

import (
	"regexp"
	"slices"
	"strings"
)

// part is the bytes that a table's partition holds on disk.
type part struct {
	Database    string `json:"database"`
	Table       string `json:"table"`
	PartitionID string `json:"partition_id"`
	// Day is the date the partition key starts with, or nil where the key holds none.
	Day   *string `json:"day"`
	Bytes int64   `json:"bytes,string"`
}

// dropped are the databases that hold telemetry by day. The others, SigNoz's metadata, analytics
// and monthly meter, count toward the cap and are never dropped.
var dropped = []string{"signoz_traces", "signoz_logs", "signoz_metrics"}

var (
	partitionID = regexp.MustCompile(`^[0-9]{8}(-[0-9]+)*$`)
	identifier  = regexp.MustCompile(`^[A-Za-z0-9_.]+$`)
)

// dayDrop is every partition of one day.
type dayDrop struct {
	Day   string
	Parts []part
	Bytes int64
}

// drops is what the trim takes. Over says that the data still passes the cap with every past day
// taken.
type drops struct {
	Days []dayDrop
	Over bool
}

// droppable says whether p is a past day's partition of telemetry that the trim may drop. A
// partition whose ID does not start with its day, as a key of another form, stays.
func (p part) droppable(today string) bool {
	return p.Day != nil && *p.Day < today && slices.Contains(dropped, p.Database) &&
		identifier.MatchString(p.Database) && identifier.MatchString(p.Table) &&
		partitionID.MatchString(p.PartitionID) && p.PartitionID[:8] == strings.ReplaceAll(*p.Day, "-", "")
}

// planDrops takes whole days, oldest first, until what is left of the rows' total is at most
// limit. today, as YYYY-MM-DD, and every later day stay. Every row counts toward the total.
func planDrops(rows []part, today string, limit int64) drops {
	var total int64
	byDay := map[string]*dayDrop{}
	for _, p := range rows {
		total += p.Bytes
		if !p.droppable(today) {
			continue
		}
		d := byDay[*p.Day]
		if d == nil {
			d = &dayDrop{Day: *p.Day}
			byDay[*p.Day] = d
		}
		d.Parts = append(d.Parts, p)
		d.Bytes += p.Bytes
	}
	var out drops
	if total <= limit {
		return out
	}
	days := make([]string, 0, len(byDay))
	for day := range byDay {
		days = append(days, day)
	}
	slices.Sort(days)
	for _, day := range days {
		if total <= limit {
			break
		}
		out.Days = append(out.Days, *byDay[day])
		total -= byDay[day].Bytes
	}
	out.Over = total > limit
	return out
}
