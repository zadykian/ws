package disks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// RootFree is root's filesystem's bytes available to a user and its size, as df counts them. So
// the blocks that ext4 keeps for root count as used.
func RootFree(ctx context.Context, m effect.Machine) (avail, size int64, err error) {
	out, err := m.Run(ctx, "stat", "-f", "-c", "%S %b %a", "/")
	if err != nil {
		return 0, 0, fmt.Errorf("root's filesystem: %w", err)
	}
	fields := strings.Fields(string(out))
	var n []int64
	for _, f := range fields {
		v, perr := strconv.ParseInt(f, 10, 64)
		if perr != nil {
			break
		}
		n = append(n, v)
	}
	if len(fields) != 3 || len(n) != 3 || n[0] <= 0 || n[1] <= 0 {
		return 0, 0, fmt.Errorf("root's filesystem: stat gives %q, not a block size and two counts", strings.TrimSpace(string(out)))
	}
	return n[0] * n[2], n[0] * n[1], nil
}

// Share is a space that a value's floor holds free.
type Share struct {
	// What names the space, as / or the pool's unreserved space.
	What        string
	Avail, Size int64
	// Key is the value whose percent is Floor.
	Key   string
	Floor int
}

// Line says what share of the space is free, and whether that falls under the floor. A share at
// the floor passes. A space of no size is under any floor.
func (s Share) Line() (line string, under bool) {
	if s.Size <= 0 {
		return fmt.Sprintf("%s has no size, under %s's %d%%", s.What, s.Key, s.Floor), true
	}
	percent := s.Avail * 100 / s.Size
	if s.Avail*100 < int64(s.Floor)*s.Size {
		return fmt.Sprintf("%s keeps %d%% free, under %s's %d%%", s.What, percent, s.Key, s.Floor), true
	}
	return fmt.Sprintf("%s keeps %d%% free, at least %s's %d%%", s.What, percent, s.Key, s.Floor), false
}
