package file

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/internal/paths"
)

// Dir is a directory with its mode and owner. Its parent must exist: list the parents first.
type Dir struct {
	M    effect.Machine
	Path string
	Mode fs.FileMode
	// UID and GID are the owner, root's by default.
	UID, GID int
	// CreateOnly leaves an existing directory alone, whatever its mode and owner, and a link to one.
	CreateOnly bool
	// Home, set by Account.Dir alone, is the home that the path lies below.
	Home string
}

type createDir struct{ d Dir }

func (c createDir) String() string {
	return fmt.Sprintf("create directory %s, owner %d:%d, mode %o", c.d.Path, c.d.UID, c.d.GID, c.d.Mode.Perm())
}

// Apply looks for a link on the way again, as writeFile's does.
func (c createDir) Apply(context.Context) error {
	if err := c.d.guard(); err != nil {
		return err
	}
	if err := paths.MakeParents(c.d.M, c.d.Home, c.d.Path, c.d.UID, c.d.GID); err != nil {
		return err
	}
	if err := c.d.M.Mkdir(c.d.Path, c.d.Mode); err != nil {
		return err
	}
	return c.d.owned().set()
}

// guard refuses a link on the way to a home directory. Another Dir is checked at its own path alone.
func (d Dir) guard() error {
	if d.Home == "" {
		return nil
	}
	return paths.GuardHome(d.M, d.Home, d.Path)
}

func (d Dir) owned() Owned {
	return Owned{M: d.M, Path: d.Path, Dir: true, Mode: d.Mode, UID: d.UID, GID: d.GID, home: d.Home}
}

// Plan plans a missing directory's creation, and otherwise asks Owned.
func (d Dir) Plan(context.Context) ([]resource.Change, error) {
	if err := d.guard(); err != nil {
		return nil, err
	}
	info, err := d.owned().stat()
	if errors.Is(err, fs.ErrNotExist) {
		return []resource.Change{createDir{d}}, nil
	}
	if err != nil {
		return nil, err
	}
	// The target of a link will do, as of macOS's /etc, since nothing changes it.
	if d.CreateOnly && info.Mode.IsDir() {
		return nil, nil
	}
	return d.owned().compare(info)
}
