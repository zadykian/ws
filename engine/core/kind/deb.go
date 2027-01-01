package kind

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/apt"
)

// debSpec is a unit of the kind deb: a .deb pinned by its version and by the SHA-256 of each
// architecture's file. Where dpkg lists the pinned version, it plans nothing.
type debSpec struct {
	base
	// Package is the package's name. The file's own name and version must match it and the pin's
	// before apt-get installs the file, which waits in fetch.CacheDir.
	Package string `toml:"package"`
	pin
	// Stop is a service that the package starts, kept stopped and disabled where it installs, for
	// a later unit to set up first.
	Stop string `toml:"stop"`
}

func (s debSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if s.Package == "" {
		return nil, errors.New("a deb takes a package")
	}
	if err := s.checkPin(); err != nil {
		return nil, err
	}
	if s.Stop != "" {
		if err := effect.CheckUnitName("stop", s.Stop); err != nil {
			return nil, err
		}
	}
	pkg := apt.Package{M: e.M, Name: s.Package, Source: s.pinned(e.M, nil)}
	var r resource.Resource = pkg
	if s.Stop != "" {
		r = held{pkg: pkg, u: e.U, unit: s.Stop}
	}
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{r}, nil }, nil
}
