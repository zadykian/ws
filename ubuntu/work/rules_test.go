package work

import (
	"slices"
	"testing"
)

// login is an ssh login's processes with its shell, pid 12, at cgroup's machine.
func login(machine string) []proc {
	return []proc{
		{pid: 10, parent: 1, exe: sshd, cgroup: machine + session},
		{pid: 11, parent: 10, exe: sshd, cgroup: machine + session},
		{pid: 12, parent: 11, exe: zsh, cgroup: machine + session, tty: true},
	}
}

// Each kind of work counts by its outermost process, and what only carries a session counts for
// nothing.
func TestGuestNamesTheWork(t *testing.T) {
	t.Parallel()
	pane := []proc{
		{pid: 20, parent: 2, exe: rex, args: []string{"server", "run"}, cgroup: rexUnit},
		{pid: 21, parent: 20, exe: zsh, args: []string{"-l"}, cgroup: rexUnit, tty: true},
	}
	zedServer := []proc{
		{pid: 10, parent: 1, exe: sshd, cgroup: session},
		{pid: 30, parent: 10, exe: zed, args: []string{"proxy"}, cgroup: session},
		{pid: 31, parent: 1, exe: zed, args: []string{"run"}, cgroup: session},
		{pid: 32, parent: 31, exe: "/usr/local/bin/gopls", cgroup: session},
		{pid: 33, parent: 32, exe: "/usr/local/bin/go", cgroup: session},
		{pid: 34, parent: 10, exe: zsh, args: []string{"-l"}, cgroup: session, tty: true},
	}
	for _, c := range []struct {
		name  string
		procs []proc
		want  []string
	}{
		{"services alone", []proc{{pid: 5, parent: 1, exe: "/usr/sbin/cron", cgroup: service}}, nil},
		{"a shell at its prompt", login(""), nil},
		{"a jump, or a kept connection", login("")[:2], nil},
		{"a command and its children", append(login(""),
			proc{pid: 13, parent: 12, exe: "/usr/bin/make", args: []string{"TOKEN=secret"}, cgroup: session, tty: true},
			proc{pid: 14, parent: 13, exe: "/usr/bin/go", cgroup: session, tty: true}),
			[]string{"this machine: make, pid 13, in a login session"}},
		{"a command of ssh, with no terminal", append(login("")[:2], proc{pid: 13, parent: 11, exe: "/usr/bin/rsync", cgroup: session}),
			[]string{"this machine: rsync, pid 13, in a login session"}},
		{"a command that outlived its login", []proc{{pid: 13, parent: 1, exe: "/usr/bin/sleep", cgroup: session}},
			[]string{"this machine: sleep, pid 13, in a login session"}},
		{"a script between two commands", append(login(""), proc{pid: 13, parent: 12, exe: "/usr/bin/bash", args: []string{"deploy.sh"}, cgroup: session, tty: true}),
			[]string{"this machine: bash, pid 13, in a login session"}},
		{"a script's command", append(login(""),
			proc{pid: 13, parent: 12, exe: "/usr/bin/bash", args: []string{"deploy.sh"}, cgroup: session, tty: true},
			proc{pid: 14, parent: 13, exe: "/usr/bin/sleep", cgroup: session, tty: true}),
			[]string{"this machine: sleep, pid 14, in a login session"}},
		{"a command in a scope of its own", append(login(""),
			proc{pid: 13, parent: 12, exe: "/usr/bin/go", cgroup: "/system.slice/run-r1.scope", tty: true}),
			[]string{"this machine: go, pid 13, in a login session"}},
		{"a scope of the user's systemd", []proc{
			{pid: 2, parent: 1, exe: "/usr/lib/systemd/systemd", cgroup: "/user.slice/user-0.slice/user@0.service/init.scope"},
			{pid: 13, parent: 2, exe: "/usr/bin/tmux", cgroup: "/user.slice/user-0.slice/user@0.service/app.slice/snap.tmux.scope"},
			{pid: 14, parent: 2, exe: "/usr/bin/dbus-daemon", cgroup: "/user.slice/user-0.slice/user@0.service/session.slice/dbus.service"},
		}, []string{"this machine: tmux, pid 13, in a scope of the user's"}},
		{"each form of a shell at its prompt", append(login("")[:2],
			proc{pid: 13, parent: 11, exe: "/usr/bin/bash", args: []string{"--norc", "-i"}, cgroup: session, tty: true},
			proc{pid: 14, parent: 11, exe: "/usr/bin/bash", args: []string{"--rcfile", "/root/rc", "-O", "extglob", "+O", "dotglob"}, cgroup: session, tty: true},
			proc{pid: 15, parent: 11, exe: "/usr/bin/bash", args: []string{"--init-file", "/root/rc", "-o", "vi", "+o", "emacs"}, cgroup: session, tty: true},
			proc{pid: 16, parent: 11, exe: "/usr/bin/zsh (deleted)", args: []string{"+x"}, cgroup: session, tty: true},
			proc{pid: 17, parent: 11, exe: "/usr/bin/dash", name: "sh", cgroup: session, tty: true},
			proc{pid: 18, parent: 11, name: "sh", cgroup: session, tty: true}), nil},
		{"a shell that runs its -c alone", append(login("")[:2], proc{pid: 13, parent: 11, exe: zsh, args: []string{"-lc", "until false; do :; done"}, cgroup: session}),
			[]string{"this machine: zsh, pid 13, in a login session"}},
		{"a zombie", append(login(""), proc{pid: 13, parent: 12, exe: "/usr/bin/make", cgroup: session, state: "Z"}), nil},

		{"Rex's server and a pane's shell", pane, nil},
		{"a pane's command", append(slices.Clone(pane), proc{pid: 22, parent: 21, exe: "/usr/bin/go", cgroup: rexUnit, tty: true}),
			[]string{"this machine: go, pid 22, in a Rex pane"}},
		{"a pane's command, which left its terminal", append(slices.Clone(pane), proc{pid: 22, parent: 21, exe: "/usr/bin/sleep", cgroup: rexUnit}),
			[]string{"this machine: sleep, pid 22, in a Rex pane"}},
		{"Rex's server, its binary replaced", []proc{{pid: 20, parent: 2, exe: rex + " (deleted)", args: []string{"server", "run"}, cgroup: rexUnit}}, nil},
		{"Rex's own command", append(slices.Clone(pane), proc{pid: 22, parent: 20, exe: "/usr/bin/git", cgroup: rexUnit}), nil},
		{"Rex's client over ssh", append(login("")[:2],
			proc{pid: 13, parent: 11, exe: zsh, args: []string{"-c", "rex attach || exit"}, cgroup: session},
			proc{pid: 14, parent: 13, exe: rex, args: []string{"attach"}, cgroup: session}), nil},

		{"Zed's server, its language servers and a terminal's shell", zedServer, nil},
		{"a command of Zed's terminal, which left it", append(slices.Clone(zedServer),
			proc{pid: 35, parent: 34, exe: "/usr/bin/make", cgroup: session, tty: true},
			proc{pid: 36, parent: 34, exe: "/usr/bin/sleep", cgroup: session}),
			[]string{"this machine: make, pid 35, in a login session", "this machine: sleep, pid 36, in a login session"}},

		{"claude that waits in a pane", append(slices.Clone(pane), proc{pid: 22, parent: 21, exe: claudeAt, name: "claude", cgroup: rexUnit, tty: true},
			proc{pid: 23, parent: 22, exe: claudeAt, name: "2.1.358", cgroup: rexUnit}),
			[]string{"this machine: claude, pid 22, in a Rex pane"}},
		{"claude in a service, its binary replaced", []proc{{pid: 40, parent: 1, exe: claudeAt + " (deleted)", name: "2.1.358", cgroup: service}},
			[]string{"this machine: claude, pid 40"}},
		{"claude below make", append(login(""),
			proc{pid: 13, parent: 12, exe: "/usr/bin/make", cgroup: session, tty: true},
			proc{pid: 14, parent: 13, exe: claudeAt, cgroup: session, tty: true}),
			[]string{"this machine: make, pid 13, in a login session", "this machine: claude, pid 14, in a login session"}},

		{"a sem run of a service", []proc{{pid: 41, parent: 1, exe: ws, args: []string{"ubuntu", "guest", "sem", "run", "build", "--", "make"}, cgroup: service}},
			[]string{"this machine: ws, pid 41"}},
		{"ws's own services", []proc{{pid: 41, parent: 1, exe: ws, args: []string{"ubuntu", "guest", "sem", "list"}, cgroup: service}}, nil},

		{"a fork's command, a shell too", []proc{{pid: 50, parent: 0, exe: zsh, args: []string{"-l"}, cgroup: forkExec, tty: true}},
			[]string{"this machine: zsh, pid 50, in a command of fork exec"}},
		{"an ssh login to a fork, in the fork", append(login(""), proc{pid: 50, exe: "/usr/bin/nc", args: []string{"127.0.0.1", "22"}, cgroup: forkExec}), nil},
		{"an ssh login to a fork, in its guest", append(login("")[:2],
			proc{pid: 13, parent: 11, exe: ws, args: []string{"ubuntu", "guest", "fork", "exec", "main-1", "--", "nc", "127.0.0.1", "22"}, cgroup: session}), nil},
	} {
		got := Guest(tree(t, append(c.procs, self)...))
		if got.Err != nil || !slices.Equal(texts(got), c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, texts(got), got.Err, c.want)
		}
	}
}

// ws typed in a session finds neither itself, what started it nor its pipeline. A job beside it
// counts, and so does a script's other command, whose group the script leads.
func TestGuestLeavesOutItsOwnJob(t *testing.T) {
	t.Parallel()
	typed := proc{pid: 900, parent: 12, exe: ws, cgroup: session, tty: true}
	inScript := typed
	inScript.parent, inScript.group = 13, 13
	script := proc{pid: 13, parent: 12, exe: "/usr/bin/bash", args: []string{"up.sh"}, cgroup: session, tty: true}
	outside := proc{pid: 900, exe: ws, cgroup: forkExec}
	for _, c := range []struct {
		name  string
		procs []proc
		want  []string
	}{
		{"typed", []proc{typed}, nil},
		{"piped to tee", []proc{typed, {pid: 901, parent: 12, group: 900, exe: "/usr/bin/tee", cgroup: session, tty: true}}, nil},
		{"beside a job", []proc{typed, {pid: 14, parent: 12, exe: "/usr/bin/go", cgroup: session, tty: true}},
			[]string{"this machine: go, pid 14, in a login session"}},
		{"in a script", []proc{script, inScript}, nil},
		{"in a script beside its job", []proc{script, inScript, {pid: 14, parent: 13, group: 13, exe: "/usr/bin/go", cgroup: session, tty: true}},
			[]string{"this machine: go, pid 14, in a login session"}},
		{"by claude", []proc{{pid: 13, parent: 12, exe: claudeAt, name: "claude", cgroup: session, tty: true},
			{pid: 900, parent: 13, exe: ws, cgroup: session}}, nil},
	} {
		if got := Guest(tree(t, append(login(""), c.procs...)...)); got.Err != nil || !slices.Equal(texts(got), c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, texts(got), got.Err, c.want)
		}
	}
	// Two commands that came from outside the guest share its group 0, though neither started the
	// other.
	m := tree(t, outside, proc{pid: 50, exe: "/usr/bin/go", cgroup: forkExec})
	for _, pid := range []string{"900", "50"} {
		m.Files["/proc/"+pid+"/stat"] = []byte(pid + " (x) S 0 0 0 0 -1\n")
	}
	if got, want := texts(Guest(m)), []string{"this machine: x, pid 50, in a command of fork exec"}; !slices.Equal(got, want) {
		t.Errorf("group 0: %q, want %q", got, want)
	}
}
