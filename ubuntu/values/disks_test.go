package values

import (
	"fmt"
	"strings"
	"testing"
)

func TestDisksKeepFifteenPercentFreeByDefault(t *testing.T) {
	if got := DefaultHost().Disks.RootFreePercent; got != 15 {
		t.Errorf("WS_DISKS_ROOT_FREE_PERCENT = %d, want 15", got)
	}
}

// A floor takes 1 to 99: 0 fails no filesystem, and 100 fails each.
func TestDisksFloorsTakeOneToNinetyNine(t *testing.T) {
	for percent, ok := range map[int]bool{-1: false, 0: false, 1: true, 15: true, 99: true, 100: false} {
		data := fmt.Sprintf("WS_DISKS_ROOT_FREE_PERCENT: %d\n", percent)
		h, err := ParseHost([]byte(data))
		if (err == nil) != ok {
			t.Errorf("%d: ParseHost = %v, want ok %v", percent, err, ok)
		}
		if err != nil && !strings.Contains(err.Error(), "WS_DISKS_ROOT_FREE_PERCENT") {
			t.Errorf("%d: %v names no key", percent, err)
		}
		if ok && h.Disks.RootFreePercent != percent {
			t.Errorf("%d: RootFreePercent = %d", percent, h.Disks.RootFreePercent)
		}
	}
}
