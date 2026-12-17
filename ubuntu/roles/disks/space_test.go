package disks

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const statRoot = "stat -f -c %S %b %a /"

// Root's share is its available blocks over its size, as df's.
func TestRootFreeReadsTheBlocks(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[statRoot] = effecttest.Result{Out: []byte("4096 1000 90\n")}
	if avail, size, err := RootFree(t.Context(), m); err != nil || avail != 4096*90 || size != 4096*1000 {
		t.Errorf("RootFree = %d, %d, %v; want 90 of 1000 blocks", avail, size, err)
	}
	for _, out := range []string{"", "4096 1000\n", "4096 x 90\n", "0 1000 90\n"} {
		m.Results[statRoot] = effecttest.Result{Out: []byte(out)}
		if _, _, err := RootFree(t.Context(), m); err == nil || !strings.Contains(err.Error(), "root's filesystem") {
			t.Errorf("%q: err = %v, want it refused", out, err)
		}
	}
}

// A share under the floor fails; one at it or over passes.
func TestShareHoldsItsFloor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		avail, size int64
		line        string
		under       bool
	}{
		{9, 100, "/ keeps 9% free, under WS_DISKS_ROOT_FREE_PERCENT's 15%", true},
		{149, 1000, "/ keeps 14% free, under WS_DISKS_ROOT_FREE_PERCENT's 15%", true},
		{15, 100, "/ keeps 15% free, at least WS_DISKS_ROOT_FREE_PERCENT's 15%", false},
		{60, 100, "/ keeps 60% free, at least WS_DISKS_ROOT_FREE_PERCENT's 15%", false},
		{0, 0, "/ has no size, under WS_DISKS_ROOT_FREE_PERCENT's 15%", true},
	} {
		line, under := Share{What: "/", Avail: c.avail, Size: c.size, Key: "WS_DISKS_ROOT_FREE_PERCENT", Floor: 15}.Line()
		if line != c.line || under != c.under {
			t.Errorf("%d of %d: %q, %v; want %q, %v", c.avail, c.size, line, under, c.line, c.under)
		}
	}
}
