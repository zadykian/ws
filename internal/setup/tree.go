package setup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

// Embedded returns the tree that this ws was built from, as git's tar.gz, or nil in a build that is
// no release's.
func Embedded() []byte { return embedded }

// ReleaseTag returns the tag that version names, which ws's build stamps in as its version. A
// pseudo-version and devel name no tag, so setup refuses them.
func ReleaseTag(version string) (string, error) {
	if !check.Release(version) {
		return "", fmt.Errorf("this ws is %s, which names no release tag: run a release's ws, "+
			"or pass --in-place to run the tree in %s as it stands", version, TreeDir)
	}
	return version, nil
}

// Tree is ws's tree in Dir, as Archive holds it: the tree of the commit that this ws was built
// from. A run replaces the whole tree where one path differs, so a file added by hand goes. It
// refuses a clone, whose commits would go with it. With InPlace it plans nothing.
type Tree struct {
	M   effect.Machine
	Dir string
	// Archive is the tree as git's tar.gz, which a release's build embeds (Embedded).
	Archive []byte
	// Tag is the release that Archive holds, which a plan names.
	Tag     string
	InPlace bool
	// AsUser is set where ws runs as a user, and root owns the tree, as on a Mac. The unpack then
	// runs through sudo, and each read stays the user's.
	AsUser bool
}

// unpackFlags are tar's for git's tar.gz. Root's tar keeps each entry's owner, 0:0, and -p its
// mode, whatever the umask.
const unpackFlags = "-x -z -p --numeric-owner"

// unlisted is the line of a path that the archive does not name, or that ws's user may not read.
// It matches no line of the archive, so the path differs.
const unlisted = "unlisted"

type unpack struct {
	t Tree
	// differ counts the paths that stand otherwise than the archive's, or is -1 where no tree stands.
	differ int
}

func (c unpack) String() string {
	if c.differ < 0 {
		return fmt.Sprintf("unpack the tree of %s into %s", c.t.Tag, c.t.Dir)
	}
	return fmt.Sprintf("replace %s by the tree of %s, where %d of its paths differ", c.t.Dir, c.t.Tag, c.differ)
}

// Apply unpacks the tree beside Dir and swaps it in. A run that fails leaves the next one to
// unpack again.
func (c unpack) Apply(ctx context.Context) error {
	run := c.t.M.RunInput
	if c.t.AsUser {
		run = c.t.M.RunRootInput
	}
	if _, err := run(ctx, c.t.Archive, "sh", "-c", SwapScript, "sh", c.t.Dir, unpackFlags); err != nil {
		return fmt.Errorf("cannot unpack the tree of %s into %s: %w", c.t.Tag, c.t.Dir, err)
	}
	return nil
}

// sweep removes what a cut run left beside a tree that needs no unpack, which would clear it.
type sweep struct {
	t    Tree
	left []string
}

func (c sweep) String() string {
	return fmt.Sprintf("remove what a cut run left beside %s: %s", c.t.Dir, strings.Join(c.left, ", "))
}

func (c sweep) Apply(ctx context.Context) error {
	run := c.t.M.Run
	if c.t.AsUser {
		run = c.t.M.RunRoot
	}
	_, err := run(ctx, "rm", append([]string{"-rf", "--"}, c.left...)...)
	return err
}

// Plan plans the unpack where the tree is missing, or where a path of it differs from the
// archive's: one changed, one missing or one more. A tree that needs none has the sweep due where
// a cut run left its staging directory or the old tree beside it.
func (t Tree) Plan(context.Context) ([]resource.Change, error) {
	if t.InPlace {
		return nil, nil
	}
	if !check.Release(t.Tag) {
		return nil, fmt.Errorf("%q is no release tag", t.Tag)
	}
	n, err := t.differing()
	if err != nil {
		return nil, err
	}
	if n != 0 {
		return []resource.Change{unpack{t, n}}, nil
	}
	var left []string
	stem := path.Join(path.Dir(t.Dir), "."+path.Base(t.Dir))
	for _, p := range []string{stem + ".staging", stem + ".old"} { // SwapScript's two names
		switch _, err := t.M.Stat(p); {
		case err == nil:
			left = append(left, p)
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}
	if len(left) == 0 {
		return nil, nil
	}
	return []resource.Change{sweep{t, left}}, nil
}

// Moves reports whether a run replaces a tree that stands: another release's, or one changed by
// hand, as either may bring other units. A missing tree moves from none, and a run in place moves
// none. A tree that Plan refuses fails here too.
func (t Tree) Moves() (bool, error) {
	if t.InPlace {
		return false, nil
	}
	n, err := t.differing()
	return n > 0, err
}

// differing counts the paths that the machine's tree and the archive hold otherwise. No tree
// counts as -1, and a Dir that is no directory as each of the archive's paths.
func (t Tree) differing() (int, error) {
	want, err := listed(t.Archive)
	if err != nil {
		return 0, err
	}
	info, err := t.M.Stat(t.Dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return -1, nil
	case err != nil:
		return 0, err
	case info.Link != "" || !info.Mode.IsDir():
		return len(want), nil
	}
	if err := refuseClone(t.M, t.Dir, t.Tag); err != nil {
		return 0, err
	}
	have := Lines{}
	if err := t.list("", want, have); err != nil {
		return 0, err
	}
	return want.Differ(have), nil
}

// refuseClone refuses a dir that holds a .git, which the tree of tag would replace with its
// commits. git's archive holds none, so one that stands is a clone's, made by hand.
func refuseClone(m effect.Machine, dir, tag string) error {
	_, err := m.Stat(path.Join(dir, ".git"))
	switch {
	case err == nil:
		return fmt.Errorf("%s holds a git repository, which the tree of %s would replace with its "+
			"commits: move it away, or pass --in-place to run it as it stands", dir, tag)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return nil
	}
	return err
}

// list adds a line for each path below rel in the tree, as listed gives the archive's. A path that
// the archive lacks takes no read and no descent, so a stray cache costs nothing. It reads as ws's
// own user, whose refused read of a file counts as a path that differs, and follows no link.
func (t Tree) list(rel string, want, have Lines) error {
	names, err := t.M.ReadDir(path.Join(t.Dir, rel))
	if err != nil {
		return err
	}
	for _, name := range names {
		p := path.Join(rel, name)
		if _, ok := want[p]; !ok {
			have[p] = unlisted
			continue
		}
		line, err := t.line(p, want, have)
		if errors.Is(err, fs.ErrPermission) {
			line, err = unlisted, nil
		}
		if err != nil {
			return err
		}
		have[p] = line
	}
	return nil
}

// line returns the line of the path p, and lists what a directory holds.
func (t Tree) line(p string, want, have Lines) (string, error) {
	full := path.Join(t.Dir, p)
	info, err := t.M.Stat(full)
	switch {
	case err != nil:
		return "", err
	case info.Link != "":
		return LinkLine(info.Link), nil
	case info.Mode.IsDir():
		if err := t.list(p, want, have); err != nil {
			return "", err
		}
		return DirLine(info.Mode), nil
	case info.Mode.IsRegular():
		body, err := t.M.ReadRootFile(full)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(body)
		return FileLine(info.Mode, sum[:]), nil
	}
	return unlisted, nil
}

// listed reads git's tar.gz into a line for each path: a directory's mode, a file's mode and
// SHA-256, or a link's target. git's archive names each directory, and the commit in a header that
// holds no path.
func listed(archive []byte) (Lines, error) {
	if len(archive) == 0 {
		return nil, errors.New("this ws holds no tree, which .tools/build embeds at a release's tag alone: " +
			"pass --in-place to run the tree as it stands")
	}
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("cannot read the tree that this ws holds: %w", err)
	}
	lines := Lines{}
	for tr := tar.NewReader(zr); ; {
		head, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, fmt.Errorf("cannot read the tree that this ws holds: %w", err)
		}
		name, mode := path.Clean(head.Name), head.FileInfo().Mode()
		switch head.Typeflag {
		case tar.TypeXGlobalHeader:
		case tar.TypeDir:
			lines[name] = DirLine(mode)
		case tar.TypeReg:
			sum := sha256.New()
			if _, err := io.Copy(sum, tr); err != nil { //nolint:gosec // ws's own archive, of its own size
				return nil, fmt.Errorf("cannot read %s of the tree that this ws holds: %w", name, err)
			}
			lines[name] = FileLine(mode, sum.Sum(nil))
		case tar.TypeSymlink:
			lines[name] = LinkLine(head.Linkname)
		default:
			return nil, fmt.Errorf("the tree that this ws holds has %s, which is neither a file, a directory nor a link", name)
		}
	}
}
