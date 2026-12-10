package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/zadykian/ws/ubuntu/handles"
)

// ListenFunc opens a unix socket at path with the mode. A test binds under its own directory.
type ListenFunc func(path string, mode fs.FileMode) (net.Listener, error)

// dirMode lets root in, and the guest's group through, as a listed guest's directory does.
const dirMode fs.FileMode = 0o710

// socketMode is the mode of a guest's socket: the directory gates it.
const socketMode fs.FileMode = 0o666

// rootSocketMode is the mode of the host's own socket.
const rootSocketMode fs.FileMode = 0o600

// ListenUnix replaces a stale socket at path, binds one, and sets its mode. It refuses to replace
// a file that is no socket. The listener removes its file as it closes.
func ListenUnix(path string, mode fs.FileMode) (net.Listener, error) {
	switch fi, err := os.Lstat(path); {
	case err == nil && fi.Mode().Type() != fs.ModeSocket:
		return nil, fmt.Errorf("%s is no socket, so ws removes none", path)
	case err == nil:
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, mode); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

// present reports whether a socket file is on disk.
func present(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// attachment is a listener and the room of its connections, which it shares with each listener of
// its subtree: top is that subtree's guest.
type attachment struct {
	ln    net.Listener
	slots chan struct{}
	top   string
}

// socketPath is the socket of the guest or fork called name.
func (s *Service) socketPath(name string) string {
	return filepath.Join(s.Dir, name, handles.Fork.HostFile)
}

// attach opens the listener of the guest or fork called name, whose directory is there, and serves
// it as that caller. The caller holds s.mu.
func (s *Service) attach(name, top string) error {
	if s.stopped {
		return errors.New("the service is stopping")
	}
	ln, err := s.Listen(s.socketPath(name), socketMode)
	if err != nil {
		return err
	}
	a := &attachment{ln: ln, slots: s.slotsOf(top), top: top}
	s.attached[name] = a
	s.wg.Go(func() { s.accept(a, Caller{Name: name}) })
	return nil
}

// slotsOf returns the slots of the subtree of the guest top. An exec holds its slot while its command
// runs, so a guest holds no more through many forks than through one. The caller holds s.mu.
func (s *Service) slotsOf(top string) chan struct{} {
	for _, a := range s.attached {
		if a.top == top {
			return a.slots
		}
	}
	return make(chan struct{}, s.PerListener)
}

// detach closes the listener of name, which removes its socket. The caller holds s.mu.
func (s *Service) detach(name string) {
	if a, ok := s.attached[name]; ok {
		_ = a.ln.Close()
		delete(s.attached, name)
	}
}

// ensureDir makes the directory of a fork, as a listed guest's is: root's, 0710, with its id as
// the group. A listed guest's is the tmpfiles' to make, so a missing one is no listener yet.
func (s *Service) ensureDir(name string, n Node) error {
	dir := filepath.Join(s.Dir, name)
	_, err := s.M.Stat(dir)
	switch {
	case err == nil && n.State.IsFork():
		// A directory that a removal left is the old fork's: its group is not this id.
		return s.own(dir, n.State.ID)
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrNotExist):
		return err
	case !n.State.IsFork():
		return fmt.Errorf("the guest %s has no directory %s yet", name, dir)
	}
	if err := s.M.Mkdir(dir, dirMode); err != nil {
		return err
	}
	return s.own(dir, n.State.ID)
}

// own gives the fork's directory its owner, root, its group, the fork's id, and its mode.
func (s *Service) own(dir string, id int) error {
	if err := s.M.Chown(dir, 0, id); err != nil {
		return err
	}
	return s.M.Chmod(dir, dirMode)
}

// reconcile gives a listener to each instance that holds an id and a directory, and takes one from
// an instance that is gone. Without apply it only names what lacks one, or holds one whose socket
// is gone. It returns those names.
func (s *Service) reconcile(t *Tree, apply bool) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var missing []string
	want := map[string]bool{}
	for _, name := range t.Names() {
		n, _ := t.Node(name)
		if n.State.ID == 0 {
			continue
		}
		want[name] = true
		_, held := s.attached[name]
		if held && s.Present(s.socketPath(name)) {
			continue
		}
		if !apply {
			missing = append(missing, name)
			continue
		}
		// A listener whose file went with its guest's directory serves no one: bind it again.
		s.detach(name)
		err := s.ensureDir(name, n)
		if err == nil {
			err = s.attach(name, t.Top(name))
		}
		if err != nil {
			s.Log(fmt.Sprintf("fork: no listener for %s: %v", name, err))
			missing = append(missing, name)
		}
	}
	if apply {
		for name := range s.attached {
			if !want[name] {
				s.detach(name)
			}
		}
	}
	return missing
}

// attachedNames returns the names that have a listener, sorted. The caller holds s.mu.
func (s *Service) attachedNames() []string {
	names := make([]string, 0, len(s.attached))
	for name := range s.attached {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
