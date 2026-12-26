package work

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"syscall"

	"github.com/zadykian/ws/engine/core/effect"
)

// process is a process as /proc shows it.
type process struct {
	pid, parent, group int
	// terminal reports whether it has a controlling terminal.
	terminal bool
	// name is its own name of 15 bytes at most, and program its binary's path, empty where none
	// reads, as a kernel thread's.
	name, program string
	argv          []string
	machine       string
	place         place
	// cgroup is its path in cgroup v2's tree.
	cgroup string
}

// base is the program's file name, or the process's own name where the path does not read.
func (p *process) base() string {
	if p.program == "" {
		return p.name
	}
	return path.Base(p.program)
}

// table is the live processes by pid, and ws's own pid.
type table struct {
	all  map[int]*process
	self int
}

// parent returns the process's parent, nil for the first of a machine.
func (t table) parent(p *process) *process { return t.all[p.parent] }

// ancestor returns the nearest ancestor of p that ok holds of, or nil.
func (t table) ancestor(p *process, ok func(*process) bool) *process {
	// A pid taken again as the table was read may close a loop, which a chain never outlasts.
	for up, left := t.parent(p), len(t.all); up != nil && left > 0; up, left = t.parent(up), left-1 {
		if ok(up) {
			return up
		}
	}
	return nil
}

// readTable reads /proc. It leaves out a zombie, which runs nothing, and a process that ends during
// the read.
func readTable(m effect.Machine) (table, error) {
	t := table{all: map[int]*process{}}
	self, err := m.Stat("/proc/self")
	if err != nil {
		return t, err
	}
	if t.self, err = strconv.Atoi(self.Link); err != nil {
		return t, fmt.Errorf("/proc/self leads to %q, which is no pid", self.Link)
	}
	names, err := m.ReadDir("/proc")
	if err != nil {
		return t, err
	}
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		p, err := readProcess(m, pid)
		if err != nil {
			return t, err
		}
		if p != nil {
			t.all[pid] = p
		}
	}
	if t.all[t.self] == nil {
		return t, fmt.Errorf("/proc lists no process %d, which is ws's own", t.self)
	}
	return t, nil
}

// readProcess returns the process, or nil where it has ended.
func readProcess(m effect.Machine, pid int) (*process, error) {
	dir := "/proc/" + strconv.Itoa(pid)
	var texts [3]string
	for i, file := range []string{"stat", "cgroup", "cmdline"} {
		data, err := m.ReadFile(dir + "/" + file)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		texts[i] = string(data)
	}
	p := &process{pid: pid}
	state, ok := p.parseStat(texts[0])
	if !ok {
		return nil, fmt.Errorf("%s/stat does not read as proc(5) gives it", dir)
	}
	if state == "Z" || state == "X" {
		return nil, nil
	}
	p.machine, p.place = locate(texts[1])
	p.cgroup = unifiedPath(texts[1])
	if args := strings.TrimSuffix(texts[2], "\x00"); args != "" {
		p.argv = strings.Split(args, "\x00")
	}
	// A kernel thread has no binary, and a guest may hide one: its own name then stands for it.
	if exe, err := m.Stat(dir + "/exe"); err == nil {
		p.program = strings.TrimSuffix(exe.Link, " (deleted)")
	}
	return p, nil
}

// parseStat reads the fields of /proc/PID/stat, and returns the state's. The name stands in
// parentheses and may hold any byte, a parenthesis too, so the fields count from the last one.
func (p *process) parseStat(text string) (state string, ok bool) {
	head, rest, ok := cutLast(text, ")")
	if !ok {
		return "", false
	}
	_, p.name, ok = strings.Cut(head, "(")
	fields := strings.Fields(rest)
	if !ok || len(fields) < 5 {
		return "", false
	}
	var numbers [4]int
	for i := range numbers {
		n, err := strconv.Atoi(fields[i+1])
		if err != nil {
			return "", false
		}
		numbers[i] = n
	}
	p.parent, p.group, p.terminal = numbers[0], numbers[1], numbers[3] != 0
	return fields[0], true
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}
