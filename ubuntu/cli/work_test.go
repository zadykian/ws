package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// procsOf puts ws's own process, 900, on m, and a fork's command, 50, where cgroup is not empty.
func procsOf(m *effecttest.Machine, cgroup string) {
	m.Dirs["/proc"] = 0o555
	m.Links["/proc/self"] = "900"
	add := func(pid, name, cgroup string) {
		m.Dirs["/proc/"+pid] = 0o555
		m.Files["/proc/"+pid+"/stat"] = []byte(pid + " (" + name + ") S 1 " + pid + " " + pid + " 0 -1\n")
		m.Files["/proc/"+pid+"/cgroup"] = []byte("0::" + cgroup + "\n")
		m.Files["/proc/"+pid+"/cmdline"] = []byte(name + "\x00")
	}
	add("900", "ws", "/system.slice/ws.service")
	if cgroup != "" {
		add("50", "make", cgroup)
	}
}

// work prints a line for each piece and exits 1, and 0 where none runs.
func TestWorkPrintsEachPieceAndExitsOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, cgroup string
		status       int
		out          string
	}{
		{"an idle guest", "", 0, "no work runs\n"},
		{"a busy fork", "/system.slice/ws-run-0123456789abcdef.scope", 1, "this machine: make, pid 50, in a command of fork exec\n"},
	} {
		e := clitest.Env()
		procsOf(e.Machine.(*effecttest.Machine), c.cgroup)
		status, out, errs := clitest.Run(e, []*cobra.Command{newGuestWorkCmd(e)}, "", "work")
		if status != c.status || out != c.out || errs != "" {
			t.Errorf("%s: status %d, out %q, errs %q; want %d, %q", c.name, status, out, errs, c.status, c.out)
		}
	}
}
