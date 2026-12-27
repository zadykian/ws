package cli

import (
	"net"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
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

// work prints a line for each piece and exits 1, and 0 where none runs. A probe that failed exits 1
// too, with the fault beside the work.
func TestWorkPrintsEachPieceAndExitsOne(t *testing.T) {
	t.Parallel()
	const scope = "/system.slice/ws-run-0123456789abcdef.scope"
	idle := filepath.Join(t.TempDir(), "none.sock")
	busy := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		wiretest.Reply(conn, wire.WorkReply{Leases: []wire.Lease{{Caller: "main", Semaphore: "build"}}})
	})
	failing := wiretest.Serve(t, func(net.Conn, wire.Request) {})
	const inFork = ": make, pid 50, in a command of fork exec\n"
	for _, c := range []struct {
		name, side, socket, cgroup string
		status                     int
		out                        string
	}{
		{"an idle host", "host", idle, "", 0, "no work runs\n"},
		{"a busy host", "host", busy, "/lxc.payload.main-1" + scope, 1, "main-1" + inFork + "main: a sem run that holds build\n"},
		{"a service that fails", "host", failing, "/lxc.payload.main-1" + scope, 1, "main-1" + inFork +
			"unknown, so it counts as work: ask the fork service what it runs: the fork service ended the call with no answer: EOF\n"},
		{"an idle guest", "guest", "", "", 0, "no work runs\n"},
		{"a busy fork", "guest", "", scope, 1, "this machine" + inFork},
	} {
		e := clitest.Env()
		procsOf(e.Machine.(*effecttest.Machine), c.cgroup)
		cmd := newGuestWorkCmd(e)
		if c.side == "host" {
			cmd = newHostWorkCmd(e, c.socket)
		}
		status, out, errs := clitest.Run(e, []*cobra.Command{cmd}, "", "work")
		if status != c.status || out != c.out || errs != "" {
			t.Errorf("%s: status %d, out %q, errs %q; want %d, %q", c.name, status, out, errs, c.status, c.out)
		}
	}
}
