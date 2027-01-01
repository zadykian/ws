package kind

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/fetch"
)

// macCache is where a tree's archives wait on macOS, which has no /var/cache.
const macCache = "/Library/Caches/ws"

// treeSpec is a unit of the kind tree: a directory unpacked from pinned archives, with no package
// around them. The archives unpack in order into a directory beside Path, which then replaces Path
// whole. So a later archive's file replaces an earlier one's, and a run cut short leaves no half
// tree. The tree's file .ws-source holds the archives' URLs, and a tree whose file holds the pins'
// plans nothing.
type treeSpec struct {
	base
	// Path is the directory, root's, at a clean absolute path below a directory of /. On macOS,
	// ws unpacks into a directory of its own, and sudo copies the tree in as root's.
	Path string `toml:"path"`
	// Strip is the leading parts of each name dropped as an archive unpacks, 0 or more.
	Strip int `toml:"strip"`
	// ArchNames spells an architecture as the archives' URLs do, the machine's name to theirs,
	// where they differ: amd64 = "x64".
	ArchNames map[string]string `toml:"arch_names"`
	// Archives are the tree's archives, one at least, unpacked in this order. Each waits in the
	// cache, so two of one file name would wait in one file, and fail the plan.
	Archives []pin `toml:"archive"`
}

func (s treeSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	switch {
	case !path.IsAbs(s.Path) || path.Clean(s.Path) != s.Path || path.Dir(s.Path) == "/":
		return nil, errors.New("path " + s.Path + " is not a clean absolute path below a directory of /")
	case s.Strip < 0:
		return nil, errors.New("strip is below 0")
	case len(s.Archives) == 0:
		return nil, errors.New("a tree takes an archive at least")
	}
	tree := fetch.Tree{M: e.M, Path: s.Path, Strip: s.Strip}
	arch := fetch.Architecture
	if e.System == MacOS {
		tree.Cache, arch = macCache, fetch.Uname
	}
	for _, a := range s.Archives {
		if err := a.checkPin(); err != nil {
			return nil, err
		}
		source := a.pinned(e.M, s.ArchNames)
		source.Arch = arch
		tree.Sources = append(tree.Sources, source)
	}
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{tree}, nil }, nil
}
