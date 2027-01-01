package kind

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/resource"
)

// binarySpec is a unit of the kind binary: a release's program, with no package around it. A
// download makes the file only where its sum matches, so a wrong sum leaves none, and the file is
// made again where it holds another content.
type binarySpec struct {
	base
	pin
	// Path is the file, root's at 0o755, at a clean absolute path.
	Path string `toml:"path"`
}

func (s binarySpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if err := s.checkPin(); err != nil {
		return nil, err
	}
	if !path.IsAbs(s.Path) || path.Clean(s.Path) != s.Path || s.Path == "/" {
		return nil, errors.New("path " + s.Path + " is not a clean absolute path of a file")
	}
	program := s.pinned(e.M, nil)
	program.Path, program.Mode = s.Path, 0o755
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{program}, nil }, nil
}
