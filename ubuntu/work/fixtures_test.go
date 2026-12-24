package work

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The cgroups of the processes that the tests make, as systemd 259 names them.
const (
	service  = "/system.slice/cron.service"
	session  = "/user.slice/user-0.slice/session-3.scope"
	rexUnit  = "/user.slice/user-0.slice/user@0.service/app.slice/rex.service"
	forkExec = "/system.slice/ws-run-0123456789abcdef.scope"
	guest    = "/lxc.payload.main"
	fork     = "/lxc.payload.main-1"
)

// The programs' paths.
const (
	sshd     = "/usr/lib/openssh/sshd-session"
	zsh      = "/usr/bin/zsh"
	rex      = "/usr/bin/rex"
	zed      = "/root/.zed_server/zed-remote-server-stable-1.33.0"
	ws       = "/usr/local/bin/ws"
	claudeAt = "/root/.local/share/claude/versions/2.1.358"
)

// proc is a process of the tree that a test makes.
type proc struct {
	pid, parent int
	exe, cgroup string
	// args are the arguments past the program's own word.
	args []string
	// tty gives it a terminal. group is its process group, its own by default.
	tty   bool
	group int
	// name is the process's own name, the program's by default, and state its state, S by default.
	name, state string
}

// self is ws as a unit runs it, in no session.
var self = proc{pid: 900, parent: 1, exe: ws, cgroup: "/system.slice/ws-upgrade.service"}

// tree is the machine whose /proc holds systemd and the processes, ws's own the one of pid 900.
func tree(t *testing.T, procs ...proc) *effecttest.Machine {
	t.Helper()
	m := effecttest.NewMachine()
	m.Dirs["/proc"] = 0o555
	m.Links["/proc/self"] = "900"
	m.Files["/proc/uptime"] = []byte("1 1\n")
	for _, p := range append([]proc{{pid: 1, exe: "/usr/lib/systemd/systemd", cgroup: "/init.scope"}}, procs...) {
		dir := "/proc/" + strconv.Itoa(p.pid)
		if p.name == "" {
			p.name = p.exe[strings.LastIndex(p.exe, "/")+1:]
			p.name = p.name[:min(len(p.name), 15)]
		}
		if p.state == "" {
			p.state = "S"
		}
		if p.group == 0 {
			p.group = p.pid
		}
		terminal := 0
		if p.tty {
			terminal = 34816
		}
		m.Dirs[dir] = 0o555
		m.Files[dir+"/stat"] = fmt.Appendf(nil, "%d (%s) %s %d %d %d %d -1 4194560 1 2\n", p.pid, p.name, p.state, p.parent, p.group, p.pid, terminal)
		m.Files[dir+"/cgroup"] = []byte("0::" + p.cgroup + "\n")
		m.Files[dir+"/cmdline"] = []byte(strings.Join(append([]string{p.exe}, p.args...), "\x00") + "\x00")
		if p.exe != "" {
			m.Links[dir+"/exe"] = p.exe
		}
	}
	return m
}

// texts returns the items as a person reads them.
func texts(r Report) []string {
	var out []string
	for _, i := range r.Items {
		out = append(out, i.String())
	}
	return out
}
