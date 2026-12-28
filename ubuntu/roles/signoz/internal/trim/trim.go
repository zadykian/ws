package trim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
)

// container is SigNoz's ClickHouse. It publishes no port, so ws asks it through Docker.
const container = "signoz-telemetrystore-clickhouse-0-0"

// The queries, one line each. A partition's day is the date its key starts with, whether the key is
// a Date alone or a tuple, and is null where the key holds none. The bytes are a string, as
// ClickHouse quotes a 64-bit integer in JSON before 25.8 and writes it bare from then on. The size
// of the parts awaiting removal is a plain text output, and a string for the same reason. So is
// what the merges and mutations in flight have written: each one's progress of its parts' size.
const (
	queryRunning  = "container ls --filter name=^" + container + "$ --filter status=running --format {{.Names}}"
	queryStarting = "container ls --filter name=^" + container + "$ --filter health=starting --format {{.Names}}"
	queryPending  = "SELECT toString(sum(bytes_on_disk)) FROM system.parts WHERE NOT active"
	queryMerging  = "SELECT toString(toUInt64(sum(progress * total_size_bytes_compressed))) FROM system.merges"
	queryToday    = "SELECT toString(today())"
	queryParts    = "SELECT database, table, partition_id, " +
		"toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) AS day, " +
		"toString(sum(bytes_on_disk)) AS bytes " +
		"FROM system.parts WHERE active AND startsWith(database, 'signoz_') " +
		"GROUP BY database, table, partition_id, partition FORMAT JSONEachRow"
)

// Trim is the step that keeps the telemetry in SigNoz's ClickHouse under a mark. The mark is set
// by the size of the ext4 volume mounted at Mount, or is MarkBytes where that is above zero.
type Trim struct {
	M         effect.Machine
	Mount     string
	MarkBytes int64
}

// Name returns the step's name.
func (Trim) Name() string { return "signoz trim" }

// WaitsOn returns none.
func (Trim) WaitsOn() string { return "" }

// query runs q in ClickHouse's client.
func (t Trim) query(ctx context.Context, q string) ([]byte, error) {
	out, err := t.M.RunRoot(ctx, "docker", "exec", container, "clickhouse-client", "--query", q)
	if err != nil {
		return nil, fmt.Errorf("clickhouse: %w", err)
	}
	return out, nil
}

// transient returns the bytes that fill the volume and are no telemetry. A drop or a merge leaves
// parts inactive, and ClickHouse removes their files after its old_parts_lifetime. A merge in
// flight writes its new part beside the parts it merges.
func (t Trim) transient(ctx context.Context) (int64, error) {
	var total int64
	for _, q := range []struct{ query, what string }{
		{queryPending, "awaiting removal"}, {queryMerging, "that the merges have written"},
	} {
		out, err := t.query(ctx, q.query)
		if err != nil {
			return 0, err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("clickhouse: the bytes %s %q are no size", q.what, bytes.TrimSpace(out))
		}
		total += n
	}
	return total, nil
}

// listed reports whether Docker lists ClickHouse's container under the query's filters.
func (t Trim) listed(ctx context.Context, query string) (bool, error) {
	out, err := t.M.RunRoot(ctx, "docker", strings.Fields(query)...)
	return len(bytes.TrimSpace(out)) > 0, err
}

// Plan reads the sizes and takes the days to drop. It plans nothing where ClickHouse does not run,
// as SigNoz may be down. Nor does it while Docker's health check awaits a first answer, as a boot
// runs the trim before ClickHouse takes a query. An unhealthy ClickHouse still fails the run.
func (t Trim) Plan(ctx context.Context) (step.Plan, error) {
	if running, err := t.listed(ctx, queryRunning); err != nil || !running {
		return step.Plan{}, err
	}
	if starting, err := t.listed(ctx, queryStarting); err != nil || starting {
		return step.Plan{}, err
	}
	// These bytes come first, as a removal between the two reads then lowers used and leaves them
	// whole: the plan drops less. A merge that ends between them counts once, as its new part.
	pending, err := t.transient(ctx)
	if err != nil {
		return step.Plan{}, err
	}
	size, used, err := t.volume(ctx)
	if err != nil {
		return step.Plan{}, err
	}
	limit, to := mark(size), low(size)
	if t.MarkBytes > 0 {
		limit, to = t.MarkBytes, t.MarkBytes
	}
	today, err := t.query(ctx, queryToday)
	if err != nil {
		return step.Plan{}, err
	}
	out, err := t.query(ctx, queryParts)
	if err != nil {
		return step.Plan{}, err
	}
	var rows []part
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p part
		if err := dec.Decode(&p); err != nil {
			return step.Plan{}, fmt.Errorf("clickhouse: the sizes of the parts: %w", err)
		}
		rows = append(rows, p)
	}
	d := planDrops(rows, strings.TrimSpace(string(today)), used-pending, limit, to)
	var p step.Plan
	for _, day := range d.Days {
		p.Changes = append(p.Changes, dropDay{t, day})
	}
	if d.Over {
		p.Changes = append(p.Changes, overMark{limit})
	}
	return p, nil
}

// Apply drops the days, and fails where the data still passes the mark.
func (Trim) Apply(ctx context.Context, p step.Plan) error {
	for _, c := range p.Changes {
		if err := c.(interface{ Apply(context.Context) error }).Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

// dropDay drops every partition of a day.
type dropDay struct {
	t Trim
	d dayDrop
}

func (c dropDay) String() string {
	return fmt.Sprintf("drop %s from %d tables, %.1f GiB", c.d.Day, len(c.d.Parts), float64(c.d.Bytes)/(1<<30))
}

// Apply drops each partition. A partition larger than ClickHouse's default of 50 GB needs the
// setting that lifts its refusal.
func (c dropDay) Apply(ctx context.Context) error {
	for _, p := range c.d.Parts {
		q := fmt.Sprintf("ALTER TABLE `%s`.`%s` DROP PARTITION ID '%s' SETTINGS max_partition_size_to_drop = 0",
			p.Database, p.Table, p.PartitionID)
		if _, err := c.t.query(ctx, q); err != nil {
			return fmt.Errorf("drop %s: %w", c.d.Day, err)
		}
	}
	return nil
}

// overMark is the data that still passes the mark once every past day is dropped.
type overMark struct{ limit int64 }

func (c overMark) String() string {
	return fmt.Sprintf("the telemetry passes the mark of %d bytes with today's data and the tables the trim never drops", c.limit)
}

// Apply fails: no drop can bring the size under the mark.
func (c overMark) Apply(context.Context) error { return errors.New(c.String()) }
