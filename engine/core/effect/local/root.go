package local

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/zadykian/ws/engine/core/effect"
)

// rootWrite fills the new file under umask 077, so that no one but root reads it before its mode
// is set. Then it gives the file its owner and mode and renames it over the target.
const rootWrite = `umask 077 && cat >"$1" && chown "$2" "$1" && chmod "$3" "$1" && mv -f "$1" "$4"`

// WriteRootFile writes a new file beside path, through sudo, then renames it over path.
func (m OSMachine) WriteRootFile(path string, data []byte, perm fs.FileMode) error {
	owner := m.Owner
	if owner == "" {
		owner = "0:0"
	}
	return m.sudoWrite(path, data, owner, perm)
}

// ReadRootFile reads the file in process, as ws's own user, once RootAttrs finds it.
func (m OSMachine) ReadRootFile(path string) ([]byte, error) {
	if _, err := m.RootAttrs(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) //nolint:gosec // the path is a unit's own, not input
	return data, m.unreadable(path, err)
}

// RootAttrs reads the owner and mode in process, as ws's own user. A path whose link leads nowhere
// is missing. A link's own owner and mode stand for it.
func (m OSMachine) RootAttrs(path string) (effect.Attrs, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP) {
			// A path under a file or at a link loop is missing too.
			return effect.Attrs{}, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
		}
		return effect.Attrs{}, m.unreadable(path, err)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return effect.Attrs{}, m.unreadable(path, err)
	}
	a := effect.Attrs{Mode: fi.Mode().Perm()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		a.UID, a.GID = int(st.Uid), int(st.Gid)
	}
	return a, nil
}

// unreadable adds ReadAdvice to a read of a root path that ws's user lacks the right to, as no sudo
// follows it. As root it adds nothing: the user is root.
func (m OSMachine) unreadable(path string, err error) error {
	if errors.Is(err, fs.ErrPermission) && os.Geteuid() != 0 {
		return fmt.Errorf("%s: root's file is not readable by ws's user: %s: %w", path, m.ReadAdvice, err)
	}
	return err
}
