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

// Owned is a path that something else makes, held to its type, owner and mode. It refuses a link,
// as a chown or a chmod would reach a target that ws never named.
type Owned struct {
	M    effect.Machine
	Path string
	// Dir says that a directory belongs at the path, and not a regular file.
	Dir  bool
	Mode fs.FileMode
	// UID and GID are the owner, root's by default.
	UID, GID int
	// home, set by Dir alone, is the home that the path lies below.
	home string
}

type setOwned struct{ o Owned }

func (c setOwned) String() string {
	return fmt.Sprintf("set owner %d:%d and mode %o of %s", c.o.UID, c.o.GID, c.o.Mode.Perm(), c.o.Path)
}

// Apply looks for a link on the way to a home's path again, as writeFile's does.
func (c setOwned) Apply(context.Context) error {
	if c.o.home != "" {
		if err := paths.GuardHome(c.o.M, c.o.home, c.o.Path); err != nil {
			return err
		}
	}
	return c.o.set()
}

func (o Owned) set() error {
	if err := o.M.Chown(o.Path, o.UID, o.GID); err != nil {
		return err
	}
	return o.M.Chmod(o.Path, o.Mode)
}

// Plan returns fs.ErrNotExist where the path is missing, as its caller makes it. Ask it before any
// read of the content, so that a link fails whatever it holds.
func (o Owned) Plan(context.Context) ([]resource.Change, error) {
	info, err := o.stat()
	if err != nil {
		return nil, err
	}
	return o.compare(info)
}

// stat describes the path. Where Stat fails, RootAttrs tells a path under a file, which is missing,
// from a denied one, whose fix it names.
func (o Owned) stat() (effect.Info, error) {
	info, err := o.M.Stat(o.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		if _, why := o.M.RootAttrs(o.Path); why != nil {
			err = why
		}
	}
	return info, err
}

func (o Owned) compare(info effect.Info) ([]resource.Change, error) {
	want, name, itself := fs.FileMode(0), "a regular file", "file"
	if o.Dir {
		want, name, itself = fs.ModeDir, "a directory", "directory"
	}
	if info.Link != "" {
		return nil, fmt.Errorf("%s is a link to %s: replace it with the %s itself", o.Path, info.Link, itself)
	}
	if info.Mode.Type() != want {
		return nil, fmt.Errorf("%s is not %s: replace it with the %s itself", o.Path, name, itself)
	}
	if info.UID != o.UID || info.GID != o.GID || info.Mode.Perm() != o.Mode.Perm() {
		return []resource.Change{setOwned{o}}, nil
	}
	return nil, nil
}
