package work

import (
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A read that fails is an error, which names the file.
func TestAFailedReadIsAnError(t *testing.T) {
	t.Parallel()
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

// A process that ends as the probe reads it is none, and a name may hold what the fields hold.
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
