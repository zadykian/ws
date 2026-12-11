// Package registry keeps the host's registries: the datasets that hold the mirrors and the build
// cache, and a unit for each registry.
package registry

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
)

// Parent holds each registry's own dataset, Mirrors the mirrors' data and Cache the build cache's.
// None is Incus's, though Incus keeps its own datasets in the same pool.
const (
	Parent  = "registry"
	Mirrors = Parent + "/mirrors"
	Cache   = Parent + "/cache"
	// MirrorsMount holds a directory of each mirror's data.
	MirrorsMount = "/var/lib/registry/mirrors"
	// CacheMount is the build cache's registry root.
	CacheMount = "/var/lib/registry/cache"
)

// property is a ZFS property and its value, as `zfs list -p` prints it.
type property struct{ name, want string }

// Datasets returns Parent, which holds no files, and the mirrors' and the build cache's datasets,
// each a legacy mount that reserves its size, as a guest's disk does. The pool is Incus's, so it
// stands before these.
func Datasets(m effect.Machine, mirrorBytes, cacheBytes int64) []resource.Resource {
	return []resource.Resource{
		dataset{m, handles.Pool + "/" + Parent, []property{{"canmount", "off"}, {"mountpoint", "none"}}},
		sized(m, handles.Pool+"/"+Mirrors, mirrorBytes),
		sized(m, handles.Pool+"/"+Cache, cacheBytes),
	}
}

// sized is a legacy mount whose quota and reservation are both bytes.
func sized(m effect.Machine, name string, bytes int64) dataset {
	size := strconv.FormatInt(bytes, 10)
	return dataset{m, name, []property{{"mountpoint", "legacy"}, {"refquota", size}, {"refreservation", size}}}
}

// dataset is a ZFS filesystem, made and kept with its properties.
type dataset struct {
	m     effect.Machine
	name  string
	props []property
}

// Plan plans a create where the dataset is missing, and a set where a property differs.
func (d dataset) Plan(ctx context.Context) ([]resource.Change, error) {
	pool, _, _ := strings.Cut(d.name, "/")
	var cols []string
	for _, p := range d.props {
		cols = append(cols, p.name)
	}
	out, err := d.m.Run(ctx, "zfs", "list", "-H", "-p", "-d", "2", "-t", "filesystem", "-o", "name,"+strings.Join(cols, ","), pool)
	if err != nil {
		return nil, fmt.Errorf("the pool %s: %w", pool, err)
	}
	var have []string
	for line := range strings.Lines(string(out)) {
		if f := strings.Split(strings.TrimSuffix(line, "\n"), "\t"); f[0] == d.name && len(f) == len(d.props)+1 {
			have = f[1:]
		}
	}
	if have == nil {
		args := []string{"create"}
		for _, p := range d.props {
			args = append(args, "-o", p.name+"="+p.want)
		}
		return []resource.Change{resource.Command{M: d.m, Name: "zfs", Args: append(args, d.name)}}, nil
	}
	var sets []string
	for i, p := range d.props {
		if have[i] != p.want {
			sets = append(sets, p.name+"="+p.want)
		}
	}
	if len(sets) == 0 {
		return nil, nil
	}
	return []resource.Change{resource.Command{M: d.m, Name: "zfs", Args: slices.Concat([]string{"set"}, sets, []string{d.name})}}, nil
}
