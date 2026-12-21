package incus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/handles"
)

// DirsConf is tmpfiles's config of the guests' directories. /run is a tmpfs, so its directories
// go at each boot, and systemd-tmpfiles-setup makes them again before any socket starts.
const DirsConf = "/etc/tmpfiles.d/ws-guests.conf"

// dirMode lets root in, and the guest's group through: its proxies run as its id, and reach the
// sockets inside, which are root's and 0666, by name.
const dirMode fs.FileMode = 0o710

// GuestDir is a guest's directory of sockets on the host: root's, with the guest's id as its group.
type GuestDir struct {
	Name string
	ID   int
}

// Path is the directory on the host.
func (d GuestDir) Path() string { return path.Join(handles.GuestsDir, d.Name) }

// line is the directory's line of DirsConf. A d line sets the mode and the group of a directory
// that is there, as one that a socket unit made 0700 and root's.
func (d GuestDir) line() string { return fmt.Sprintf("d %s %04o 0 %d -", d.Path(), dirMode, d.ID) }

// dirsFile is DirsConf, a line a guest, in the order of their names.
func dirsFile(m effect.Machine, dirs []GuestDir) file.File {
	lines := []string{file.Header("#"), "# Each guest's directory of sockets: root's, and its id's group, which passes it alone."}
	for _, d := range slices.SortedFunc(slices.Values(dirs), func(a, b GuestDir) int { return strings.Compare(a.Name, b.Name) }) {
		lines = append(lines, d.line())
	}
	return file.File{M: m, Path: DirsConf, Content: []byte(strings.Join(lines, "\n") + "\n"), Mode: 0o644}
}

// strayDirs are the directories of the strays that hold an id. A stray keeps its sockets until ws
// ubuntu host guests remove takes them.
func strayDirs(held []Instance, strays []string) []GuestDir {
	var dirs []GuestDir
	for _, inst := range held {
		id, err := strconv.Atoi(inst.Config[handles.IDKey])
		if err == nil && slices.Contains(strays, inst.Name) {
			dirs = append(dirs, GuestDir{Name: inst.Name, ID: id})
		}
	}
	return dirs
}

// Dirs are the guests' directories, which systemd-tmpfiles makes from DirsConf. It leaves a link or
// a file at a directory's path with a warning and exits 0, so the plan refuses both.
type Dirs struct {
	M      effect.Machine
	Guests []GuestDir
}

// Plan plans tmpfiles's create where a directory is missing, or holds another mode or owner.
func (d Dirs) Plan(ctx context.Context) ([]resource.Change, error) {
	var off []string
	for _, g := range d.Guests {
		attrs, err := file.Owned{M: d.M, Path: g.Path(), Dir: true, GID: g.ID, Mode: dirMode}.Plan(ctx)
		missing := errors.Is(err, fs.ErrNotExist)
		if err != nil && !missing {
			return nil, err
		}
		if missing || len(attrs) > 0 {
			off = append(off, g.Path())
		}
	}
	if len(off) == 0 {
		return nil, nil
	}
	return []resource.Change{createDirs{m: d.M, paths: off}}, nil
}

type createDirs struct {
	m     effect.Machine
	paths []string
}

func (c createDirs) String() string {
	noun := "the directory"
	if len(c.paths) > 1 {
		noun = "the directories"
	}
	return fmt.Sprintf("set %s %s by systemd-tmpfiles --create %s", noun, strings.Join(c.paths, ", "), DirsConf)
}

func (c createDirs) Apply(ctx context.Context) error {
	_, err := c.m.Run(ctx, "systemd-tmpfiles", "--create", DirsConf)
	return err
}

// DirLeft reports whether the guest name still has its directory, or its line of DirsConf, by which
// each boot makes the directory again.
func DirLeft(m effect.Machine, name string) (bool, error) {
	text, kept, err := withoutLine(m, name)
	if err != nil || !bytes.Equal(kept, text) {
		return err == nil, err
	}
	_, err = m.RootAttrs(GuestDir{Name: name}.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// RemoveDir takes the guest name's line out of DirsConf, and its directory away with its sockets.
func RemoveDir(ctx context.Context, m effect.Machine, name string) error {
	text, kept, err := withoutLine(m, name)
	if err != nil {
		return err
	}
	if !bytes.Equal(kept, text) {
		if err := m.WriteAtomic(DirsConf, kept, effect.Attrs{Mode: 0o644}); err != nil {
			return err
		}
	}
	_, err = m.RunRoot(ctx, "rm", "-rf", "--", GuestDir{Name: name}.Path())
	return err
}

// withoutLine reads DirsConf, and gives its text and that text without the guest name's line. A
// missing file is empty.
func withoutLine(m effect.Machine, name string) (text, kept []byte, err error) {
	text, err = m.ReadRootFile(DirsConf)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	dir := GuestDir{Name: name}.Path()
	for line := range bytes.Lines(text) {
		if fields := strings.Fields(string(line)); len(fields) < 2 || fields[1] != dir {
			kept = append(kept, line...)
		}
	}
	return text, kept, nil
}
