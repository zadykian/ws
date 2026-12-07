package registry

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/ubuntu/values"
)

// unitsDir holds the units' files and, in multi-user.target.wants, a link to each that boot starts.
const (
	unitsDir  = "/etc/systemd/system"
	instances = "ws-registry@"
)

// cacheDropIn is the build cache's drop-in, which narrows its unit to its own dataset and the
// loopback. Instances write it beside the cache's config, so that its unit restarts once on either.
//
//go:embed files/ws-registry-cache.conf
var cacheDropIn []byte

// Service is the unit of the registry that name gives: a mirror's upstream, or CacheName.
func Service(name string) string { return instances + name + ".service" }

// Instances are the build cache's config, drop-in and unit, then each mirror's, enabled and running, which
// restart where the config changes. A mirror that the list lacks has its unit stopped and disabled,
// then its data and its config removed. That comes before any start, so that a port it frees is free
// for a new mirror.
// The file that names the mirrors for the guests comes last, so that a guest never reads a mirror
// that does not run. The parts are one resource, whose plan reads them all before one is applied,
// so that a changed config is still due as its unit plans.
func Instances(m effect.Machine, u effect.Units, reg values.Registry) ([]resource.Resource, error) {
	named, err := Ports(m, reg)
	if err != nil {
		return nil, err
	}
	gone, err := goneMirrors(m, reg.Mirrors)
	if err != nil {
		return nil, err
	}
	rs := []resource.Resource{file.Dir{M: m, Path: ConfigDir, Mode: 0o755, CreateOnly: true}}
	for _, up := range gone {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: Service(up), Disabled: true, Run: systemd.Stopped},
			file.Absent{M: m, Path: path.Join(MirrorsMount, up)}, file.Absent{M: m, Path: ConfigFile(up)})
	}
	cache := file.File{M: m, Path: ConfigFile(CacheName), Mode: 0o644, Content: CacheConfig()}
	dropInDir := path.Join(unitsDir, Service(CacheName)+".d")
	dropIn := file.File{M: m, Path: path.Join(dropInDir, "data.conf"), Mode: 0o644, Content: cacheDropIn}
	rs = append(rs, cache, file.Dir{M: m, Path: dropInDir, Mode: 0o755, CreateOnly: true}, dropIn,
		systemd.DaemonReload{U: u, Watch: []resource.Resource{dropIn}},
		systemd.Unit{M: m, U: u, Name: Service(CacheName), Enabled: true, Run: systemd.Running, Watch: []resource.Resource{cache, dropIn}})
	for _, mir := range named.Mirror {
		conf := file.File{M: m, Path: ConfigFile(mir.Upstream), Mode: 0o644, Content: Config(mir.Upstream, mir.Number())}
		rs = append(rs, conf, systemd.Unit{M: m, U: u, Name: Service(mir.Upstream), Enabled: true, Run: systemd.Running, Watch: []resource.Resource{conf}})
	}
	text, err := toml.Marshal(named)
	if err != nil {
		return nil, err
	}
	content := append([]byte(file.Header("#")+"\n"), text...)
	return []resource.Resource{resource.Joined(append(rs, file.File{M: m, Path: values.MirrorsFile, Mode: 0o644, Content: content}))}, nil
}

// Ports returns the file that names the mirrors as the next run writes it. A mirror that the file
// there holds keeps its port, so that no guest, whose Docker reads the file's last push, finds
// another registry at it.
func Ports(m effect.Machine, reg values.Registry) (values.Mirrors, error) {
	var prev values.Mirrors
	data, err := m.ReadFile(values.MirrorsFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return prev, err
	}
	if err == nil {
		if err := toml.Unmarshal(data, &prev); err != nil {
			return prev, fmt.Errorf("%s: %w", values.MirrorsFile, err)
		}
	}
	return reg.File(prev), nil
}

// goneMirrors are the upstreams that a config, an enabled unit or a directory of data holds, and the
// list lacks. The data is read too, so that a mirror whose removal failed after its config went is
// still found. A name of another form is no mirror's: mirrors.toml, the writable registry's config
// and any other file stay.
func goneMirrors(m effect.Machine, mirrors []string) ([]string, error) {
	var found []string
	for _, f := range []struct{ dir, prefix, suffix string }{
		{ConfigDir, "", ".yml"}, {unitsDir + "/multi-user.target.wants", instances, ".service"}, {MirrorsMount, "", ""},
	} {
		names, err := m.ReadDir(f.dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, n := range names {
			n, ok := strings.CutPrefix(n, f.prefix)
			if n, ok2 := strings.CutSuffix(n, f.suffix); ok && ok2 && values.IsMirrorName(n) && !slices.Contains(mirrors, n) && !slices.Contains(found, n) {
				found = append(found, n)
			}
		}
	}
	slices.Sort(found)
	return found, nil
}
