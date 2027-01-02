package work

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// noService is a socket's path where no fork service has run, as before a host's first setup.
func noService(t *testing.T) string { return filepath.Join(t.TempDir(), "forks-root.sock") }

// The host reads each guest and fork by its cgroup, and names it. A login that jumps through the
// host to the guest is work of the guest alone.
func TestHostNamesTheGuestsWork(t *testing.T) {
	t.Parallel()
	inFork := []proc{
		{pid: 50, parent: 1, exe: "/usr/bin/go", cgroup: fork + forkExec},
		{pid: 51, parent: 1, exe: "/usr/bin/dockerd", cgroup: fork + "/system.slice/docker.service"},
	}
	jump := []proc{{pid: 60, parent: 1, exe: sshd, cgroup: session}}
	inGuest := append(login(guest), proc{pid: 13, parent: 12, exe: claudeAt, name: "claude", cgroup: guest + session, tty: true})
	got := Host(t.Context(), tree(t, slices.Concat([]proc{self}, jump, inGuest, inFork)...), noService(t))
	want := []string{"main: claude, pid 13, in a login session", "main-1: go, pid 50, in a command of fork exec"}
	if got.Err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("%q, %v; want %q", texts(got), got.Err, want)
	}
	if got := Host(t.Context(), tree(t, append(login(guest), self)...), noService(t)); got.Err != nil || len(got.Items) != 0 {
		t.Errorf("a guest's shell at its prompt: %q, %v", texts(got), got.Err)
	}
}

// One guest's work is that of its init's cgroup, whose name may be a fork's, and what the fork
// service runs for it.
func TestGuestOnHostNamesThatGuestAlone(t *testing.T) {
	t.Parallel()
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		wiretest.Reply(conn, wire.WorkReply{
			Commands: map[string]int{"main-1": 1},
			Leases:   []wire.Lease{{Caller: "main", Semaphore: "build"}, {Caller: "review", Semaphore: "build"}},
		})
	})
	m := tree(t, self,
		proc{pid: 40, parent: 1, exe: "/usr/lib/systemd/systemd", cgroup: fork + "/init.scope"},
		proc{pid: 50, parent: 40, exe: claudeAt, name: "claude", cgroup: fork + session},
		proc{pid: 51, parent: 1, exe: claudeAt, name: "claude", cgroup: guest + session},
		proc{pid: 52, parent: 1, exe: claudeAt, name: "claude", cgroup: session})
	got := GuestOnHost(t.Context(), m, sock, "main", 40)
	want := []string{"main: claude, pid 50, in a login session", "main: a sem run that holds build"}
	if got.Err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("%q, %v; want %q", texts(got), got.Err, want)
	}
	for name, init := range map[string]int{"a process that is gone": 41, "a process of the host": 52} {
		if got := GuestOnHost(t.Context(), m, sock, "main", init); got.Err == nil || len(got.Items) != 0 {
			t.Errorf("%s: %q, %v; want an error", name, texts(got), got.Err)
		}
	}
}

// What the fork service runs counts beside the processes, each by its owner.
func TestHostNamesWhatTheForkServiceRuns(t *testing.T) {
	t.Parallel()
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		if req.Op != wire.OpWork {
			t.Errorf("the host asked %q", req.Op)
		}
		wiretest.Reply(conn, wire.WorkReply{
			Commands: map[string]int{"main-2": 2, "main-1": 1},
			Leases:   []wire.Lease{{Caller: "main", Semaphore: "build"}, {Caller: wire.RootCaller, Semaphore: "build", Waits: true}},
			Rounds:   []wire.Round{{PR: "acme/ws#7", Guest: "review"}},
		})
	})
	got := Host(t.Context(), tree(t, self), sock)
	want := []string{
		"main-1: an open command of the fork service", "main-2: 2 open commands of the fork service",
		"main: a sem run that holds build", "this machine: a sem run that waits for build",
		"review: the review round of acme/ws#7",
	}
	if got.Err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("%q, %v; want %q", texts(got), got.Err, want)
	}
}

// A read that fails is an error, and the work that the other read found stays named.
func TestAFailedReadStandsBesideTheWork(t *testing.T) {
	t.Parallel()
	dead := noService(t)
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", dead)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = ln.Close()
	if _, err := os.Stat(dead); err != nil {
		t.Fatal(err)
	}
	busy := append(login(guest), self, proc{pid: 13, parent: 12, exe: "/usr/bin/go", cgroup: guest + session, tty: true})
	got := Host(t.Context(), tree(t, busy...), dead)
	if !errors.Is(got.Err, client.ErrNoService) || len(got.Items) != 1 {
		t.Errorf("a service that does not answer: %q, %v", texts(got), got.Err)
	}

	for file, text := range map[string]string{"/proc/self": "", "/proc/7/stat": "7 (x) S 1"} {
		m := tree(t, self, proc{pid: 7, parent: 1, exe: "/usr/bin/go", cgroup: service})
		if text == "" {
			delete(m.Links, file)
		} else {
			m.Files[file] = []byte(text)
		}
		if got := Guest(m); got.Err == nil || !strings.Contains(got.Err.Error(), file) {
			t.Errorf("%s does not read: %v", file, got.Err)
		}
	}
}

// ending is a machine whose process 15 ends between the open and the read of a file of its /proc.
type ending struct{ *effecttest.Machine }

func (m ending) ReadFile(path string) ([]byte, error) {
	if path == "/proc/15/cgroup" {
		return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.ESRCH}
	}
	return m.Machine.ReadFile(path)
}

// A process that ends during the read is none, and a name may hold what the fields hold.
func TestGuestReadsAChangingTree(t *testing.T) {
	t.Parallel()
	m := tree(t, append(login(""), self,
		proc{pid: 13, parent: 12, exe: "/usr/bin/go", cgroup: session, tty: true},
		proc{pid: 14, parent: 12, exe: "/usr/bin/x", name: "a) R 1\x1b[2J", cgroup: session, tty: true},
		proc{pid: 15, parent: 12, exe: "/usr/bin/go", cgroup: session, tty: true})...)
	delete(m.Files, "/proc/13/cmdline")
	got := Guest(ending{m})
	if want := []string{"this machine: a) R 1?[2J, pid 14, in a login session"}; got.Err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("%q, %v; want %q", texts(got), got.Err, want)
	}
}

// The upkeep of one instance is that of its init's cgroup, whose name may be another instance's.
func TestUpkeepOnHostNamesThatInstanceAlone(t *testing.T) {
	t.Parallel()
	const upgrade = "/system.slice/apt-daily-upgrade.service"
	m := tree(t, self,
		proc{pid: 40, parent: 1, exe: "/usr/lib/systemd/systemd", cgroup: fork + "/init.scope"},
		proc{pid: 50, parent: 40, exe: "/usr/bin/python3.14", name: "unattended-upgr", cgroup: fork + upgrade},
		proc{pid: 51, parent: 1, exe: "/usr/bin/dpkg", cgroup: guest + upgrade},
		proc{pid: 52, parent: 1, exe: "/usr/bin/dpkg", cgroup: upgrade})
	want := []string{"main-3: unattended-upgr, pid 50, changes packages"}
	if got := UpkeepOnHost(m, "main-3", 40); got.Err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("%q, %v; want %q", texts(got), got.Err, want)
	}
	for name, init := range map[string]int{"a process that is gone": 41, "a process of the host": 52} {
		if got := UpkeepOnHost(m, "main-3", init); got.Err == nil || len(got.Items) != 0 {
			t.Errorf("%s: %q, %v; want an error", name, texts(got), got.Err)
		}
	}
}

// Upkeep names what apt's services, the secrets' fetch and the first setup run, and each dpkg, on every
// machine. Work names none of them.
func TestUpkeepNamesWhatARebootWouldCut(t *testing.T) {
	t.Parallel()
	const upgrade = "/system.slice/apt-daily-upgrade.service"
	m := tree(t, self,
		proc{pid: 40, parent: 1, exe: "/usr/bin/python3.14", name: "unattended-upgr", cgroup: guest + upgrade},
		proc{pid: 41, parent: 1, exe: "/usr/bin/apt-get", cgroup: "/system.slice/apt-daily.service"},
		proc{pid: 42, parent: 1, exe: "/usr/bin/dpkg", cgroup: fork + service},
		proc{pid: 43, parent: 1, exe: "/usr/bin/python3.14", name: "unattended-upgr", cgroup: "/system.slice/unattended-upgrades.service"},
		proc{pid: 44, parent: 1, exe: "/usr/local/bin/mise", cgroup: "/system.slice/ws-secrets-fetch.service"},
		proc{pid: 45, parent: 1, exe: "/usr/local/bin/ws", cgroup: "/system.slice/ws-first-setup.service"},
	)
	want := []string{"this machine: apt-get, pid 41, changes packages",
		"this machine: mise, pid 44, in the secrets' fetch, which may set the host up",
		"this machine: ws, pid 45, in the host's first setup", "main: unattended-upgr, pid 40, changes packages",
		"main-1: dpkg, pid 42, changes packages"}
	if r := Upkeep(m); r.Err != nil || !slices.Equal(texts(r), want) {
		t.Errorf("Upkeep = %q, %v; want %q", texts(r), r.Err, want)
	}
	if r := Guest(m); r.Err != nil || len(r.Items) != 0 {
		t.Errorf("Guest = %q, %v; want no work", texts(r), r.Err)
	}
	if r := Upkeep(effecttest.NewMachine()); r.Err == nil {
		t.Error("a machine with no /proc gave no error")
	}
}
