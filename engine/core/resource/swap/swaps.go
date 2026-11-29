package swap

import (
	"fmt"
	"strconv"
	"strings"
)

// area is one swap area of /proc/swaps.
type area struct {
	Path    string
	File    bool  // a swap file, not a partition or a device
	UsedKiB int64 // what it holds swapped out
}

// swapAreas parses /proc/swaps, whose size and used columns are in KiB, and returns its areas. The
// kernel escapes a space in a path as \040.
func swapAreas(swaps string) ([]area, error) {
	var areas []area
	for i, line := range strings.Split(swaps, "\n") {
		f := strings.Fields(line)
		if i == 0 && len(f) > 0 && f[0] == "Filename" || len(f) == 0 {
			continue
		}
		if len(f) < 5 {
			return nil, fmt.Errorf("/proc/swaps line %d has %d columns, want 5", i+1, len(f))
		}
		used, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("/proc/swaps line %d: %w", i+1, err)
		}
		areas = append(areas, area{Path: strings.ReplaceAll(f[0], `\040`, " "), File: f[1] == "file", UsedKiB: used})
	}
	return areas, nil
}
