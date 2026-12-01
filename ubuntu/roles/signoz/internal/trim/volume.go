package trim

import (
	"context"
	"fmt"
	"strings"
)

// volume returns the size and the used bytes of the ext4 volume at t.Mount. It fails where no ext4
// is mounted there, which faults a ClickHouse that runs with no volume under it.
func (t Trim) volume(ctx context.Context) (size, used int64, err error) {
	fstype, err := t.M.Run(ctx, "findmnt", "-n", "-o", "FSTYPE", "--mountpoint", t.Mount)
	if err != nil {
		return 0, 0, fmt.Errorf("clickhouse's volume: no ext4 mount at %s: %w", t.Mount, err)
	}
	if got := strings.TrimSpace(string(fstype)); got != "ext4" {
		return 0, 0, fmt.Errorf("clickhouse's volume: %s holds no ext4 mount, but %q", t.Mount, got)
	}
	out, err := t.M.Run(ctx, "stat", "-f", "-c", "%S %b %f", t.Mount)
	if err != nil {
		return 0, 0, fmt.Errorf("clickhouse's volume: %w", err)
	}
	var bsize, blocks, free int64
	if _, err := fmt.Sscan(string(out), &bsize, &blocks, &free); err != nil || bsize <= 0 || blocks <= 0 || free < 0 || free > blocks {
		return 0, 0, fmt.Errorf("clickhouse's volume: stat -f of %s printed %q, no sizes", t.Mount, strings.TrimSpace(string(out)))
	}
	return blocks * bsize, (blocks - free) * bsize, nil
}
