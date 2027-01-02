package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The slices' drop-ins, which the host's units of incus write.
const (
	systemSliceDropIn = "/etc/systemd/system/system.slice.d/ws.conf"
	dockerSliceDropIn = "/etc/systemd/system/docker.slice.d/ws.conf"
)

// A guest and a fork sit at the cgroup root at the weight 100, so the host's slices weigh ten
// times one. A guest writes neither drop-in: its docker.slice is its own machine's.
func TestTheHostsSlicesOutweighTheGuests(t *testing.T) {
	t.Parallel()
	const head = "# Written by github.com/zadykian/ws, whose next run replaces any change made here."
	m := effecttest.NewMachine()
	units := loadHost(t, kind.Env{M: m}, hostPlaced(t, ""))
	applyUnit(t, units, "file/incus-slice")
	applyUnit(t, units, "file/incus-docker-slice")
	for path, lines := range map[string]string{
		systemSliceDropIn: "[Slice]\nCPUWeight=1000\nMemoryLow=12.5%\n",
		dockerSliceDropIn: "[Slice]\nCPUWeight=1000\nMemoryLow=6.25%\n",
	} {
		got := string(m.Files[path])
		if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, lines) {
			t.Errorf("%s =\n%s\nwant the header, then the comment, then\n%s", path, got, lines)
		}
	}
	guest := specLines(t, "guest", values.Default())
	for _, unit := range []string{"file/incus-slice", "file/incus-docker-slice"} {
		if slices.Contains(guest, unit) {
			t.Errorf("a guest loads %s", unit)
		}
	}
}
