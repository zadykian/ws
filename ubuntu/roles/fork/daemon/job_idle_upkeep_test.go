package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// cgroupName is the name that the fork's cgroup bears in the tests, another than the fork's. LXC adds a
// number so where a cgroup of the fork's name is left over.
func cgroupName(fork string) string { return fork + "-9" }

// aptUpgrade is the cgroup of the night's upgrade in the fork.
func aptUpgrade(fork string) string {
	return "/lxc.payload." + cgroupName(fork) + "/system.slice/apt-daily-upgrade.service"
}

// processes gives the machine a /proc with ws's own process and the init of each running fork, whose
// PID is the fork's id.
func processes(m *effecttest.Machine, forks ...Instance) {
	m.Dirs["/proc"], m.Links["/proc/self"] = 0o555, "900"
	process(m, 900, "/usr/local/bin/ws", "/system.slice/ws-forks.service")
	for _, f := range forks {
		if id := ParseState(f.Config).ID; f.Status == "Running" {
			initAt(m, f.Name, id)
			process(m, id, "/usr/lib/systemd/systemd", "/lxc.payload."+cgroupName(f.Name)+"/init.scope")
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
	if n := h.searches("a-1") + h.searches("a-2"); n != 0 {
		t.Errorf("%d searches of a-1 and a-2 amid their upgrades, want none", n)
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

// An upgrade that begins during the guard's check, which may take minutes, holds the fork too, a clean
// one and one with work. It starts no idle again either, so the first sweep after it takes both.
func TestUpkeepDuringTheCheckHolds(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-3"] = nil
	h.duringSearch("a-1", func() { process(h.m.Machine, 40, "/usr/bin/apt-get", aptUpgrade("a-1")) })
	h.duringSearch("a-2", func() { process(h.m.Machine, 41, "/usr/bin/apt-get", aptUpgrade("a-2")) })
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if h.m.Files["/proc/40/stat"] == nil || h.m.Files["/proc/41/stat"] == nil {
		t.Fatalf("calls = %q, want a check of a-1 and one of a-2", h.m.Calls)
	}
	if got := h.taken(); len(got) != 0 {
		t.Errorf("stopped and deleted %q, want none amid the upgrades", got)
	}
	h.m.Streamers = nil
	ends(h.m.Machine, 40)
	ends(h.m.Machine, 41)
	h.sweepAt(t, time.Hour+time.Second)
	if got := h.taken(); !slices.Contains(got, "a-1") || !slices.Contains(got, "a-2") {
		t.Errorf("stopped and deleted %q, want a-1 and a-2 by the first sweep past their upgrades", got)
	}
}

// A read of the fork's init or of the processes that fails holds the fork, as does a fork that Incus
// gives in part. The journal says so once an idle, not each sweep.
func TestAFailedReadOfUpkeepHolds(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		breaks func(*idleHost)
		want   string
	}{
		"no process of its init": {func(h *idleHost) { ends(h.m.Machine, 900002) }, fs.ErrNotExist.Error()},
		"no answer of Incus": {func(h *idleHost) {
			h.m.Results[readCommand("a-1")] = effecttest.Result{Err: errors.New("incusd is down")}
		}, "incusd is down"},
		"an entry in part": {func(h *idleHost) {
			h.m.Results[readCommand("a-1")] = effecttest.Result{Out: []byte(`[{"name":"a-1","status":"Error"}]`)}
		}, "the instance a-1: incus cannot read it now, as while it stops"},
	} {
		h := newIdleHost(t)
		tc.breaks(h)
		h.sweepAt(t, 0)
		for at := time.Hour; at < time.Hour+10*time.Minute; at += time.Minute {
			h.sweepAt(t, at)
		}
		if got := h.taken(); slices.Contains(got, "a-1") {
			t.Errorf("%s: stopped and deleted %q, want a-1 kept", name, got)
		}
		failed := slices.DeleteFunc(slices.Clone(h.logs), func(l string) bool { return !strings.Contains(l, "a check of a-1 failed") })
		if len(failed) != 1 || !strings.Contains(failed[0], tc.want) {
			t.Errorf("%s: logs = %q, want one line of a-1's failed check in an idle, with %q", name, h.logs, tc.want)
		}
	}
}
