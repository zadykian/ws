package daemon

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// cgroupName is the name that the fork's cgroup bears in the tests, another than the fork's. LXC adds a
// number so where a cgroup of the fork's name is left over.
func cgroupName(fork string) string { return fork + "-9" }

// aptUpgrade is the cgroup of the night's upgrade in the fork.
func aptUpgrade(fork string) string {
	return "/lxc.payload." + cgroupName(fork) + "/system.slice/apt-daily-upgrade.service"
}

// processes gives the machine a /proc with ws's own process and the init of each running fork.
func processes(m *effecttest.Machine, forks ...Instance) {
	m.Dirs["/proc"], m.Links["/proc/self"] = 0o555, "900"
	process(m, 900, "/usr/local/bin/ws", "/system.slice/ws-forks.service")
	for _, f := range forks {
		if f.State.PID > 0 {
			process(m, f.State.PID, "/usr/lib/systemd/systemd", "/lxc.payload."+cgroupName(f.Name)+"/init.scope")
		}
	}
}

// process starts a process of the program and the cgroup.
func process(m *effecttest.Machine, pid int, program, cgroup string) {
	dir := "/proc/" + strconv.Itoa(pid)
	m.Dirs[dir], m.Links[dir+"/exe"] = 0o555, program
	m.Files[dir+"/stat"] = fmt.Appendf(nil, "%d (%s) S 1 %d %d 0 -1 4194560 1 2\n", pid, path.Base(program), pid, pid)
	m.Files[dir+"/cgroup"] = []byte("0::" + cgroup + "\n")
	m.Files[dir+"/cmdline"] = []byte(program + "\x00")
}

// ends ends the process.
func ends(m *effecttest.Machine, pid int) {
	dir := "/proc/" + strconv.Itoa(pid)
	delete(m.Dirs, dir)
	delete(m.Links, dir+"/exe")
	maps.DeleteFunc(m.Files, func(name string, _ []byte) bool { return strings.HasPrefix(name, dir+"/") })
}

// taken returns the forks that Incus stopped or deleted.
func (h *idleHost) taken() []string { return slices.Concat(stops(h.m.Calls), deletes(h.m.Calls)) }

// A fork past its idle amid the night's upgrade stays up, and the upgrade starts no idle again. So the
// first sweep after it stops the fork, or removes a clean one. No sweep amid it runs the guard's check,
// which holds the fork's locks. The other forks go as before.
func TestUpkeepHoldsTheSweep(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	clean, checked := h.svc.Clean, []string{}
	h.svc.Clean = func(ctx context.Context, n Node) (bool, error) {
		checked = append(checked, n.Name)
		return clean(ctx, n)
	}
	process(h.m.Machine, 40, "/usr/bin/python3.14", aptUpgrade("a-1"))
	process(h.m.Machine, 41, "/usr/bin/dpkg", aptUpgrade("a-2"))
	h.sweepAt(t, 0)
	h.sweepAt(t, 10*time.Minute+time.Second)
	h.sweepAt(t, 25*time.Minute)
	if got := h.taken(); slices.Contains(got, "a-1") || slices.Contains(got, "a-2") || !slices.Contains(got, "a-3") {
		t.Fatalf("stopped and deleted %q amid the upgrades of a-1 and a-2, want a-3 alone", got)
	}
	if len(h.logs) == 0 || slices.ContainsFunc(h.logs, func(l string) bool { return !strings.Contains(l, "a-3") }) {
		t.Errorf("logs = %q, want a-3's stop alone", h.logs)
	}
	if len(checked) != 0 {
		t.Errorf("checked %q amid their upgrades, want none", checked)
	}
	ends(h.m.Machine, 40)
	ends(h.m.Machine, 41)
	h.sweepAt(t, 25*time.Minute+time.Second)
	if got := deletes(h.m.Calls); !slices.Equal(got, []string{"a-1"}) {
		t.Errorf("deleted %q, want the clean a-1 by the first sweep past its upgrade", got)
	}
	if got := stops(h.m.Calls); !slices.Contains(got, "a-2") {
		t.Errorf("stopped %q, want a-2 by the first sweep past its upgrade", got)
	}
}

// An upgrade that begins during the guard's checks, which may take minutes, holds the fork too. a-1's
// begins in the check of its removal, and a-2's in the one whose answer its stop would keep. It starts
// no idle again either, so the first sweep after it takes both.
func TestUpkeepDuringTheCheckHolds(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-3"] = nil
	clean := h.svc.Clean
	h.svc.Clean = func(ctx context.Context, n Node) (bool, error) {
		if n.Name == "a-1" {
			process(h.m.Machine, 40, "/usr/bin/apt-get", aptUpgrade("a-1"))
		}
		return clean(ctx, n)
	}
	a2 := forkNode("a-2", "a", "Running", 900003, 1, "")
	a2.Config[KeyDirs] = `["/src"]`
	h.m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""), a2)}
	h.m.Streamers = map[string]effecttest.Streamer{
		gitLine("/src", "rev-parse", "--show-toplevel"): func(context.Context, effect.StreamSpec) (int, error) {
			process(h.m.Machine, 41, "/usr/bin/apt-get", aptUpgrade("a-2"))
			return 1, nil
		},
	}
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if h.m.Files["/proc/40/stat"] == nil || h.m.Files["/proc/41/stat"] == nil {
		t.Fatalf("calls = %q, want a check of a-1 and one of a-2", h.m.Calls)
	}
	if got := h.taken(); len(got) != 0 {
		t.Errorf("stopped and deleted %q, want none amid the upgrades", got)
	}
	h.svc.Clean, h.m.Streamers = clean, nil
	ends(h.m.Machine, 40)
	ends(h.m.Machine, 41)
	h.sweepAt(t, time.Hour+time.Second)
	if got := h.taken(); !slices.Contains(got, "a-1") || !slices.Contains(got, "a-2") {
		t.Errorf("stopped and deleted %q, want a-1 and a-2 by the first sweep past their upgrades", got)
	}
}

// A read of the processes that fails holds the fork, and the journal says so once an idle, not each
// sweep.
func TestAFailedReadOfUpkeepHolds(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	ends(h.m.Machine, 900002)
	h.sweepAt(t, 0)
	for at := time.Hour; at < time.Hour+10*time.Minute; at += time.Minute {
		h.sweepAt(t, at)
	}
	if got := h.taken(); slices.Contains(got, "a-1") {
		t.Errorf("stopped and deleted %q, want a-1 kept, as its processes do not read", got)
	}
	failed := slices.DeleteFunc(slices.Clone(h.logs), func(l string) bool { return !strings.Contains(l, "a check of a-1 failed") })
	if len(failed) != 1 || !strings.Contains(failed[0], fs.ErrNotExist.Error()) {
		t.Errorf("logs = %q, want one line of a-1's failed check in an idle", h.logs)
	}
}
