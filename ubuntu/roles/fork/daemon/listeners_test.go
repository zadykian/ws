package daemon

import (
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// fakeListener is a listener that holds no socket: Accept waits for Close.
type fakeListener struct {
	path   string
	closed chan struct{}
	once   sync.Once
}

func (l *fakeListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}
func (l *fakeListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *fakeListener) Addr() net.Addr { return &net.UnixAddr{Name: l.path, Net: "unix"} }

// fakeListen records the sockets that it opens, with their modes.
type fakeListen struct {
	mu    sync.Mutex
	paths map[string]fs.FileMode
	open  map[string]*fakeListener
	gone  map[string]bool
}

func (f *fakeListen) listen(path string, mode fs.FileMode) (net.Listener, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.paths == nil {
		f.paths, f.open = map[string]fs.FileMode{}, map[string]*fakeListener{}
	}
	l := &fakeListener{path: path, closed: make(chan struct{})}
	f.paths[path], f.open[path] = mode, l
	return l, nil
}

// isClosed reports whether the listener at path was closed.
func (f *fakeListen) isClosed(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.open[path].closed:
		return true
	default:
		return false
	}
}

// service returns a service over the fake machine, whose sockets are fakes too.
func service(t *testing.T, m *effecttest.Machine, f *fakeListen) *Service {
	t.Helper()
	svc := New(m, f.listen, limitsOf(Limits{}))
	svc.Present = func(path string) bool { return !f.gone[path] }
	svc.Dir = "/run/ws/guests"
	svc.attached = map[string]*attachment{}
	svc.base = t.Context()
	svc.reader = &Reader{M: m, Now: time.Now, TTL: time.Second}
	t.Cleanup(func() {
		svc.mu.Lock()
		for name := range svc.attached {
			svc.detach(name)
		}
		svc.mu.Unlock()
		svc.wg.Wait()
	})
	return svc
}

func TestListenersReconcile(t *testing.T) {
	m, f := effecttest.NewMachine(), &fakeListen{}
	// The guests' directories are tmpfiles', so they are there. A fork's is the service's to make.
	m.Dirs["/run/ws/guests/a"], m.Dirs["/run/ws/guests/b"] = 0o710, 0o710
	svc := service(t, m, f)
	tree := treeOf(t, incusList(t, held{name: "a", id: 900001}, held{name: "b", id: 900002}, held{name: "a-1", id: 900003, parent: "a"},
		held{name: "foreign"}))
	if missing := svc.reconcile(tree, true); len(missing) != 0 {
		t.Fatalf("missing = %v", missing)
	}
	svc.mu.Lock()
	got := svc.attachedNames()
	svc.mu.Unlock()
	if !slices.Equal(got, []string{"a", "a-1", "b"}) {
		t.Errorf("listeners = %v, want each instance that holds an id, and no foreign one", got)
	}
	if mode := f.paths["/run/ws/guests/a-1/fork.sock"]; mode != 0o666 {
		t.Errorf("a socket's mode = %o, want 666: the directory gates it", mode)
	}
	if m.Dirs["/run/ws/guests/a-1"] != 0o710 || m.Owners["/run/ws/guests/a-1"] != [2]int{0, 900003} {
		t.Errorf("a fork's directory = %o, owner %v, want 710 and root with the fork's id", m.Dirs["/run/ws/guests/a-1"], m.Owners["/run/ws/guests/a-1"])
	}
	if _, made := m.Owners["/run/ws/guests/a"]; made {
		t.Error("a listed guest's directory was changed: tmpfiles owns it")
	}

	// A new guest attaches, and a gone one detaches.
	m.Dirs["/run/ws/guests/c"] = 0o710
	tree = treeOf(t, incusList(t, held{name: "a", id: 900001}, held{name: "c", id: 900004}))
	svc.reconcile(tree, true)
	svc.mu.Lock()
	got = svc.attachedNames()
	svc.mu.Unlock()
	if !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("listeners = %v after b and a-1 went and c came", got)
	}
	if !f.isClosed("/run/ws/guests/b/fork.sock") || !f.isClosed("/run/ws/guests/a-1/fork.sock") {
		t.Error("the listener of a gone instance stays open")
	}
}

// A guest whose directory the tmpfiles have not made has no listener, and reconcile says so.
func TestReconcileNamesAGuestWithNoDirectory(t *testing.T) {
	m, f := effecttest.NewMachine(), &fakeListen{}
	svc := service(t, m, f)
	list := incusList(t, held{name: "a", id: 900001})
	missing := svc.reconcile(treeOf(t, list), true)
	if !slices.Equal(missing, []string{"a"}) || len(f.paths) != 0 {
		t.Errorf("missing = %v, sockets = %v", missing, f.paths)
	}
	// With no apply it changes nothing and names the same.
	m.Dirs["/run/ws/guests/a"] = 0o710
	if missing := svc.reconcile(treeOf(t, list), false); !slices.Equal(missing, []string{"a"}) || len(f.paths) != 0 {
		t.Errorf("a check: missing = %v, sockets = %v", missing, f.paths)
	}
}

// A stale socket of a service that died is replaced, a file that is no socket is not, and the mode is set.
func TestListenUnixReplacesAStaleSocketAndSetsItsMode(t *testing.T) {
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "fork.sock")
	stale, err := ListenUnix(path, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	// A listener that is not closed leaves its file: that is what a killed service leaves.
	stale.(interface{ SetUnlinkOnClose(bool) }).SetUnlinkOnClose(false)
	_ = stale.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("no stale socket: %v", err)
	}
	ln, err := ListenUnix(path, 0o666)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o666 {
		t.Errorf("mode = %v, %v, want 666", fi, err)
	}
	_ = ln.Close()
	if _, err := os.Lstat(path); err == nil {
		t.Error("the socket stays after its listener closed")
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(path, 0o666); err == nil {
		t.Error("a file that is no socket was replaced")
	}
}

// A listener whose socket went with its guest's directory is named by a check and bound again by a run.
func TestReconcileBindsAgainWhereTheSocketIsGone(t *testing.T) {
	m, f := effecttest.NewMachine(), &fakeListen{gone: map[string]bool{}}
	m.Dirs["/run/ws/guests/a"] = 0o710
	svc := service(t, m, f)
	tree := treeOf(t, incusList(t, held{name: "a", id: 900001}))
	svc.reconcile(tree, true)
	sock := "/run/ws/guests/a/fork.sock"
	old := f.open[sock]
	f.gone[sock] = true
	if missing := svc.reconcile(tree, false); !slices.Equal(missing, []string{"a"}) || f.open[sock] != old {
		t.Errorf("a check: missing = %v, want a, with no change", missing)
	}
	if missing := svc.reconcile(tree, true); len(missing) != 0 || f.open[sock] == old {
		t.Errorf("a run: missing = %v, want a bound again", missing)
	}
	select {
	case <-old.closed:
	default:
		t.Error("the old listener stays open")
	}
}

// A directory that a removal left, cut before its rm, takes the group of the new fork of its name.
func TestEnsureDirGivesAStaleForksDirectoryItsGroup(t *testing.T) {
	m := effecttest.NewMachine()
	svc := service(t, m, &fakeListen{})
	m.Dirs["/run/ws/guests/a-2"] = 0o700
	m.Owners["/run/ws/guests/a-2"] = [2]int{0, 900003}
	if err := svc.ensureDir("a-2", Node{State: State{ID: 900007, Parent: "a"}}); err != nil {
		t.Fatal(err)
	}
	if got := m.Owners["/run/ws/guests/a-2"]; got != [2]int{0, 900007} || m.Dirs["/run/ws/guests/a-2"] != dirMode {
		t.Errorf("owner = %v, mode = %v, want 0:900007 and %v", got, m.Dirs["/run/ws/guests/a-2"], dirMode)
	}
}
