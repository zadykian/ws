package values

import (
	"fmt"
	"strings"
	"testing"
)

func TestDisksKeepFifteenPercentFreeByDefault(t *testing.T) {
	t.Parallel()
	if d := DefaultHost().Disks; d.RootFreePercent != 15 || d.PoolFreePercent != 15 {
		t.Errorf("the floors = %+v, want 15 each", d)
	}
}

// A floor takes 1 to 99: 0 fails no space, and 100 fails each.
func TestDisksFloorsTakeOneToNinetyNine(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WS_DISKS_ROOT_FREE_PERCENT", "WS_DISKS_POOL_FREE_PERCENT"} {
		for percent, ok := range map[int]bool{-1: false, 0: false, 1: true, 15: true, 99: true, 100: false} {
			h, err := ParseHost(fmt.Appendf(nil, "%s: %d\n", key, percent))
			if (err == nil) != ok {
				t.Errorf("%s %d: ParseHost = %v, want ok %v", key, percent, err, ok)
			}
			if err != nil && !strings.Contains(err.Error(), key) {
				t.Errorf("%s %d: %v names no key", key, percent, err)
			}
			if got := map[string]int{"WS_DISKS_ROOT_FREE_PERCENT": h.Disks.RootFreePercent, "WS_DISKS_POOL_FREE_PERCENT": h.Disks.PoolFreePercent}[key]; ok && got != percent {
				t.Errorf("%s %d: read %d", key, percent, got)
			}
		}
	}
}
