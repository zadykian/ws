package daemon

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A mount that a crash left goes at the next reconcile: a's next start would bind it and find the
// root shown. One is read-only past a's add, one read-write where a stopped since.
func TestReconcileTakesDownAMountThatStayed(t *testing.T) {
	t.Parallel()
	for options, status := range map[string]string{"ro,nosuid,nodev,relatime": "Running", "rw,relatime": "Stopped"} {
		m, part := mountsHost(t)
		a := guestA()
		a.Status = status
		a.Devices["fork-7"] = shown("a-2")
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a, bornA2())}
		m.Files[mountinfo] = []byte(mountLineOf("a-2", options))
		aShows(m, "a-2")
		if err := part.Reconcile(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if got, want := runs(m.Calls), []string{umountA2}; !slices.Equal(got, want) {
			t.Errorf("%s mount, a %s: runs = %q, want %q", options, status, got, want)
		}
	}
}

// A reconcile reads the host's table of mounts once for all forks, and once more only to remove the
// directories of those that are gone.
func TestReconcileReadsTheHostsMountsOnce(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-7": shown("a-2"), "fork-9": shown("a-2-1")}
	all[2].Devices = map[string]map[string]string{"fork-9": shown("a-2-1")}
	for _, c := range []struct {
		dirs []string
		want int
	}{{[]string{"a-1", "a-2", "a-2-1"}, 1}, {[]string{"a-1", "a-9", "b-9"}, 2}} {
		m, part := devicesHost(t, all)
		mountResults(m, "b-9", 900012)
		aShows(m, "a-1", "a-2", "a-2-1")
		m.Dirs[forksDir] = 0o700
		for _, name := range c.dirs {
			m.Dirs[mountDir(name)] = 0o755
		}
		if err := part.Reconcile(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if got := len(callsWith(m.Calls, "read home "+mountinfo)); got != c.want {
			t.Errorf("directories of %q: reads of the host's mounts = %d, want %d", c.dirs, got, c.want)
		}
	}
}
