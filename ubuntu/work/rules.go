package work

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// place is where a process runs, as its cgroup says.
type place int

const (
	// elsewhere is a service, the kernel or a container of Docker's: no person's work.
	elsewhere place = iota
	loginSession
	// rexPane is Rex's server, whose panes it holds: a user unit, in no login session.
	rexPane
	// userScope is a scope of the user's systemd, which a session's systemd-run or snap makes.
	userScope
	// forkCommand is the scope of a fork exec, in the fork.
	forkCommand
)

// in says the place in an item.
func (p place) in() string {
	return map[place]string{
		loginSession: ", in a login session", rexPane: ", in a Rex pane",
		userScope: ", in a scope of the user's", forkCommand: ", in a command of fork exec",
	}[p]
}

// payload starts the cgroup of each of Incus's instances in the host's tree, before its name.
const payload = "lxc.payload."

// locate reads /proc/PID/cgroup: the instance that holds the process, empty for the machine that ws
// runs on, and its place there. A cgroup of an unknown form names no instance, and its place still
// counts.
func locate(text string) (machine string, in place) {
	user := false
	for part := range strings.SplitSeq(unifiedPath(text), "/") {
		if name, ok := strings.CutPrefix(part, payload); ok {
			machine, in, user = name, elsewhere, false
			continue
		}
		scope, isScope := strings.CutSuffix(part, ".scope")
		switch {
		case in != elsewhere:
		case isScope && strings.HasPrefix(scope, wire.ScopePrefix):
			in = forkCommand
		case isScope && strings.HasPrefix(scope, "session-"):
			in = loginSession
		case part == "rex.service":
			in = rexPane
		case isScope && user && scope != "init":
			in = userScope
		case strings.HasPrefix(part, "user@"):
			user = true
		}
	}
	return machine, in
}

// unifiedPath returns the path of cgroup v2's one tree.
func unifiedPath(text string) string {
	for line := range strings.Lines(text) {
		if p, ok := strings.CutPrefix(line, "0::"); ok {
			return strings.TrimSuffix(p, "\n")
		}
	}
	return ""
}

// processWork returns the work that the processes show, the outermost process of each piece. ws's
// own process, with what started it, is none, or a ws update typed in a shell would find itself.
func processWork(m effect.Machine) ([]Item, error) {
	t, err := readTable(m)
	if err != nil {
		return nil, fmt.Errorf("read the processes: %w", err)
	}
	t.inherit()
	own := t.own()
	works := func(p *process) bool { return !own[p.pid] && t.works(p) }
	claudes := func(p *process) bool { return !own[p.pid] && claude(p) }
	var out []Item
	for _, p := range t.sorted() {
		// A reader looks for claude, so an item names it below another's work too, as make's.
		outer := works
		if claude(p) {
			outer = claudes
		}
		if !works(p) || t.ancestor(p, outer) != nil {
			continue
		}
		name := p.name
		if claude(p) {
			name = "claude"
		}
		out = append(out, Item{Machine: wire.Printable(p.machine), What: fmt.Sprintf("%s, pid %d%s", wire.Printable(name), p.pid, p.place.in())})
	}
	return out, nil
}

// sorted returns the processes by machine, then by pid.
func (t table) sorted() []*process {
	return slices.SortedFunc(maps.Values(t.all), func(a, b *process) int {
		return cmp.Or(strings.Compare(a.machine, b.machine), cmp.Compare(a.pid, b.pid))
	})
}

// inherit gives a process with no place of its own that of its nearest ancestor with one. A
// systemd-run --scope typed in a session moves its command out of the session's cgroup.
func (t table) inherit() {
	placed := func(p *process) bool { return p.place != elsewhere }
	found := map[int]place{}
	for pid, p := range t.all {
		if up := t.ancestor(p, placed); p.place == elsewhere && up != nil && up.machine == p.machine {
			found[pid] = up.place
		}
	}
	for pid, in := range found {
		t.all[pid].place = in
	}
}

// own returns the pids of ws's process, its ancestors, and the rest of its pipeline, as tee's. A
// group that an ancestor leads is a script's, whose other processes are work. So are those of
// group 0, which a guest shows for each group that began outside it.
func (t table) own() map[int]bool {
	self := t.all[t.self]
	out := map[int]bool{t.self: true}
	t.ancestor(self, func(p *process) bool {
		out[p.pid] = true
		return false
	})
	if self.group == 0 || self.group != t.self && out[self.group] {
		return out
	}
	for pid, p := range t.all {
		if p.group == self.group {
			out[pid] = true
		}
	}
	return out
}

// works reports whether the process is work.
func (t table) works(p *process) bool {
	switch {
	case claude(p), semRun(p):
		return true
	case p.place == elsewhere, wire.Jump(p.argv):
		return false
	case p.place == forkCommand:
		return true
	case carries(p):
		return false
	case shell(p):
		// A shell with a child waits on it, so the child decides, as of a zsh -c that runs Rex.
		return !prompts(p.argv) && !t.hasChild(p)
	}
	return !t.ofServer(p)
}

// claude reports whether the process is claude's, whose updates keep each version's binary under
// its number.
func claude(p *process) bool {
	return p.name == "claude" || p.base() == "claude" || strings.Contains(p.program, "/claude/versions/")
}

// semRun reports whether the process is a ws ubuntu guest sem run, which holds its slot from a
// service too.
func semRun(p *process) bool {
	i := slices.Index(p.argv, "sem")
	return p.base() == "ws" && i >= 0 && i+1 < len(p.argv) && p.argv[i+1] == "run"
}

// server reports whether the process is Rex's, whose server runs a person's terminals, or Zed's,
// whose terminals are ssh logins of their own. A Mac asleep holds either open, so neither is work.
func server(p *process) bool {
	return p.base() == "rex" || strings.HasPrefix(p.base(), "zed-remote-serv")
}

// carries reports whether the process carries a session, and is none of what it runs.
func carries(p *process) bool {
	return server(p) || slices.Contains([]string{"sshd", "sshd-session", "sshd-auth", "login"}, p.base())
}

// ofServer reports whether Rex's or Zed's server runs the process for itself, outside a terminal, as
// Zed's language servers.
func (t table) ofServer(p *process) bool {
	if p.terminal {
		return false
	}
	up := t.ancestor(p, func(a *process) bool { return a.terminal || server(a) })
	return up != nil && server(up)
}

func shell(p *process) bool {
	return slices.Contains([]string{"bash", "dash", "sh", "zsh"}, p.base())
}

// prompts reports whether a shell's arguments make it read its commands from a person: no -c, and
// no script.
func prompts(argv []string) bool {
	for i := 1; i < len(argv); i++ {
		switch w := argv[i]; {
		case w == "-o", w == "+o", w == "-O", w == "+O", w == "--rcfile", w == "--init-file":
			i++
		case strings.HasPrefix(w, "--"), strings.HasPrefix(w, "+"):
		case !strings.HasPrefix(w, "-"), strings.Contains(w, "c"):
			return false
		}
	}
	return true
}

func (t table) hasChild(p *process) bool {
	for _, c := range t.all {
		if c.parent == p.pid {
			return true
		}
	}
	return false
}
