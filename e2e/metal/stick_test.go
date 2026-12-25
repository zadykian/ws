package metal

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// stickSize is the size of the stick, a sparse file.
	stickSize = "8G"
	// stickTable is an MBR with one partition of FAT32's type, 1 MiB in, as macOS's diskutil erases
	// a disk by FAT32 and MBRFormat. stickAt is that start as mtools takes it.
	stickTable = "label: dos\nstart=2048, type=b\n"
	stickAt    = "@@1M"
	// copyBound bounds each of the two copies of the ISO's files, of 2.7 GiB.
	copyBound = 5 * time.Minute
)

// makeStick writes the one USB stick of a bare-metal install: the ISO's files and ws's answers, in a
// FAT32 volume named CIDATA. FAT holds no symlink, so the ISO's stay out, and the case prints them.
func (m *machine) makeStick(ctx context.Context) error {
	tree, stick := m.path("iso"), m.path("stick")
	if err := os.Mkdir(tree, 0o700); err != nil {
		return err
	}
	for _, c := range []e2e.Cmd{
		{Args: []string{"bsdtar", "-xf", m.iso, "-C", tree}, Bound: copyBound},
		{Args: []string{"truncate", "-s", stickSize, stick}},
		{Args: []string{"sfdisk", "--quiet", stick}, Stdin: strings.NewReader(stickTable)},
		{Args: []string{"mkfs.vfat", "-F", "32", "-n", "CIDATA", "-h", "2048", "--offset", "2048", stick}},
	} {
		if err := c.Run(ctx).Exits(0); err != nil {
			return err
		}
	}
	links, err := dropSymlinks(tree)
	if err != nil {
		return err
	}
	fmt.Printf("the stick leaves out the ISO's symlinks: %s\n", strings.Join(links, ", "))
	files, err := os.ReadDir(tree)
	if err != nil {
		return err
	}
	args := []string{"mcopy", "-s", "-i", stick + stickAt}
	for _, file := range files {
		args = append(args, filepath.Join(tree, file.Name()))
	}
	args = append(args, filepath.Join(m.seed, "user-data"), filepath.Join(m.seed, "meta-data"), "::")
	return errors.Join(e2e.Cmd{Args: args, Bound: copyBound}.Run(ctx).Exits(0), os.RemoveAll(tree))
}

// dropSymlinks deletes each symlink under dir, and gives them as "NAME -> TARGET".
func dropSymlinks(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	var links []string
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type() != fs.ModeSymlink {
			return err
		}
		target, err := root.Readlink(name)
		if err != nil {
			return err
		}
		links = append(links, name+" -> "+target)
		return root.Remove(name)
	})
	return links, errors.Join(err, root.Close())
}

// TestDropSymlinks wants the symlinks of a tree such as the ISO's gone, one to its own directory
// too, and each file kept.
func TestDropSymlinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	release := filepath.Join(dir, "dists/resolute/Release")
	e2e.Fatal(t, errors.Join(
		os.MkdirAll(filepath.Dir(release), 0o700),
		os.WriteFile(release, []byte("Suite: resolute\n"), 0o600),
		os.Symlink("resolute", filepath.Join(dir, "dists/stable")),
		os.Symlink(".", filepath.Join(dir, "ubuntu")),
	))
	got, err := dropSymlinks(dir)
	e2e.Fatal(t, err)
	if want := []string{"dists/stable -> resolute", "ubuntu -> ."}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, link := range []string{"dists/stable", "ubuntu"} {
		if _, err := os.Lstat(filepath.Join(dir, link)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s stands after it, or reads as %v", link, err)
		}
	}
	if text, err := os.ReadFile(release); err != nil || string(text) != "Suite: resolute\n" { //nolint:gosec // the test's own directory
		t.Errorf("the file reads as %q, %v", text, err)
	}
}
