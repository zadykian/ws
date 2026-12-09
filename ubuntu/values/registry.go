package values

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
)

// Registry is the host's WS_REGISTRY: the pull-through mirrors of image registries that every
// guest's Docker reads, and the writable registry for the guests' build cache (roles/registry).
type Registry struct {
	// Mirrors are the registries to mirror, each a DNS name, as ghcr.io. An empty list runs none.
	Mirrors []string `yaml:"mirrors"`
	// Mirror is the size of the mirrors' dataset in the pool, which it reserves: a whole number of
	// MiB, GiB or TiB, as 100GiB.
	Mirror string `yaml:"mirror"`
	// Cache is the size of the build cache's dataset, which it reserves too, in the form of Mirror.
	Cache string `yaml:"cache"`
}

// MirrorsFile names each mirror, with the address that a guest's Docker takes it at. The host
// writes it, and pushes it to every guest, whose Docker reads its mirrors from it.
const MirrorsFile = "/etc/ws/registry/mirrors.toml"

// Mirrors is MirrorsFile's form. It holds no credential: a mirror never holds one.
type Mirrors struct {
	Mirror []Mirror `toml:"mirror"`
	// Retired are the mirrors that the list dropped, the first dropped first. Each keeps its number
	// from a new mirror, as a fork's Docker keeps its parent's file and would send it the pulls.
	Retired []Mirror `toml:"retired,omitempty"`
}

// ReadMirrors returns MirrorsFile as it stands. A missing file is an error that wraps fs.ErrNotExist,
// so that each reader says what a missing file means to it.
func ReadMirrors(m effect.Machine) (Mirrors, error) {
	var got Mirrors
	data, err := m.ReadFile(MirrorsFile)
	if err != nil {
		return got, err
	}
	if err := toml.Unmarshal(data, &got); err != nil {
		return got, fmt.Errorf("%s: %w", MirrorsFile, err)
	}
	return got, nil
}

// Mirror is a mirror of MirrorsFile. It holds its upstream's name and the upstream's server, which
// a guest falls back to. It holds its address on the guest's loopback too, as http://127.0.0.1:14401.
type Mirror struct {
	Upstream string `toml:"upstream"`
	Server   string `toml:"server"`
	Address  string `toml:"address"`
}

var (
	// mirrorName is a DNS name of two labels or more, in lower case. Its last label starts with a
	// letter, so that no IPv4 address is a name: a mirror never reaches a private address by one.
	mirrorName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]([a-z0-9-]*[a-z0-9])?$`)
)

// dockerHub is the name that Docker's client gives Docker Hub, whose registry is another host.
const dockerHub = "docker.io"

// defaultRegistry is what a host runs with where its file names none. It mirrors the three
// registries that images come from most, and gives the mirrors and the cache 100 GiB each.
func defaultRegistry() Registry {
	return Registry{Mirrors: []string{dockerHub, "ghcr.io", "mcr.microsoft.com"}, Mirror: "100GiB", Cache: "100GiB"}
}

// Remote returns the URL of the upstream's registry.
func Remote(upstream string) string {
	if upstream == dockerHub {
		return "https://registry-1.docker.io"
	}
	return "https://" + upstream
}

// MirrorBytes returns the mirrors' dataset's size in bytes. A size that check refuses gives 0.
func (r Registry) MirrorBytes() int64 {
	n, _ := sizeBytes(r.Mirror)
	return n
}

// CacheBytes returns the build cache's dataset's size in bytes. A size that check refuses gives 0.
func (r Registry) CacheBytes() int64 {
	n, _ := sizeBytes(r.Cache)
	return n
}

// IsMirrorName reports whether name is a registry's name that WS_REGISTRY takes.
func IsMirrorName(name string) bool { return mirrorName.MatchString(name) }

// check refuses the mirrors that the role could not run.
func (r Registry) check() error {
	if len(r.Mirrors) > handles.MaxMirrors {
		return fmt.Errorf("WS_REGISTRY mirrors holds %d names: it takes %d at most", len(r.Mirrors), handles.MaxMirrors)
	}
	for i, name := range r.Mirrors {
		switch {
		case !mirrorName.MatchString(name):
			return fmt.Errorf("WS_REGISTRY mirrors holds %q: each takes a lower-case DNS name with a dot, as ghcr.io, and no scheme or port", name)
		case slices.Contains(r.Mirrors[:i], name):
			return fmt.Errorf("WS_REGISTRY mirrors holds %s twice", name)
		}
	}
	for _, s := range [][2]string{{"mirror", r.Mirror}, {"cache", r.Cache}} {
		if _, ok := sizeBytes(s[1]); !ok {
			return fmt.Errorf("WS_REGISTRY %s is %q: it takes a whole number of MiB, GiB or TiB that fits 63 bits of bytes, as 100GiB", s[0], s[1])
		}
	}
	return nil
}

// number returns the mirror's place among the ports, counted from 1, as its address in the last
// run's file holds it. A mirror whose address is no mirror's gives 0.
func (m Mirror) number() int {
	port, ok := strings.CutPrefix(m.Address, "http://127.0.0.1:")
	n, err := strconv.Atoi(port)
	n -= handles.MirrorBase
	if !ok || err != nil || n < 1 || n > handles.MaxMirrors || m.Address != "http://"+handles.MirrorAddr(n) {
		return 0
	}
	return n
}

// File returns the mirrors as MirrorsFile holds them, in the list's order, and each one's number. A
// mirror that prev, the file of the last run, holds, live or retired, keeps its address. A guest's
// Docker reads the address from that file, so no guest finds another registry at a port that it
// holds. A new mirror takes the lowest address that none holds, so that a first run gives the Nth
// mirror the Nth. Where none is free, it takes the address retired first.
func (r Registry) File(prev Mirrors) (Mirrors, []int) {
	numbers := make([]int, len(r.Mirrors))
	taken := map[int]bool{}
	for i, name := range r.Mirrors {
		for _, p := range slices.Concat(prev.Mirror, prev.Retired) {
			if n := p.number(); numbers[i] == 0 && p.Upstream == name && n > 0 && !taken[n] {
				numbers[i], taken[n] = n, true
			}
		}
	}
	var f Mirrors
	for _, p := range slices.Concat(prev.Retired, prev.Mirror) {
		if n := p.number(); n > 0 && !taken[n] && !slices.Contains(r.Mirrors, p.Upstream) {
			f.Retired, taken[n] = append(f.Retired, p), true
		}
	}
	next := 1
	for i, name := range r.Mirrors {
		for numbers[i] == 0 {
			switch {
			case next <= handles.MaxMirrors && taken[next]:
				next++
			case next > handles.MaxMirrors && len(f.Retired) > 0:
				numbers[i], f.Retired = f.Retired[0].number(), f.Retired[1:]
			default:
				numbers[i], taken[next] = next, true
			}
		}
		f.Mirror = append(f.Mirror, Mirror{Upstream: name, Server: Remote(name), Address: "http://" + handles.MirrorAddr(numbers[i])})
	}
	return f, numbers
}
