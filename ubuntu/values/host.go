package values

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
)

// Host is every key of a host's file. A role that runs on the guest and the host reads the same
// section by the same name, so a section is the guest's. Fans, Cable, Ikeward, Signoz, Incus,
// Forks, Registry and Semaphores are the host's own: the roles that read them run on the host
// alone. Security holds a host's own keys of a role that runs on both.
type Host struct {
	Base    Base    `yaml:",inline"`
	Docker  Docker  `yaml:",inline"`
	Fans    Fans    `yaml:",inline"`
	Cable   Cable   `yaml:",inline"`
	Ikeward Ikeward `yaml:",inline"`
	// Security is the security role's keys that a host alone holds.
	Security Security `yaml:",inline"`
	Signoz   Signoz   `yaml:",inline"`
	Incus    Incus    `yaml:",inline"`
	// Forks is the fork service's bounds (roles/fork), a table of its own.
	Forks Forks `yaml:"WS_FORKS"`
	// Registry is the pull-through mirrors of the registries (roles/registry), a table of its own.
	Registry Registry `yaml:"WS_REGISTRY"`
	// Semaphores is the counts of the fork service's semaphores (roles/fork), a table of its own.
	Semaphores Semaphores `yaml:"WS_SEMAPHORES"`
}

// DefaultHost returns each key's default value, the guest's for a section it shares.
func DefaultHost() Host {
	d := Default()
	return Host{
		Base: d.Base, Docker: d.Docker, Fans: defaultFans(), Cable: Cable{}, Ikeward: Ikeward{}, Security: Security{}, Signoz: defaultSignoz(), Incus: defaultIncus(), Forks: defaultForks(), Registry: defaultRegistry(), Semaphores: Semaphores{},
	}
}

// defaultSignoz returns SigNoz's keys as the host's own SigNoz takes them.
func defaultSignoz() Signoz {
	return Signoz{URL: "http://127.0.0.1:3301", RetentionDays: 90, StorageCapGiB: 256, StorageCapDiskPercent: 25, Dashboards: []string{"host", "claude"}}
}

// ParseHost returns the values that data gives over DefaultHost. It refuses a key that no role of
// the host knows, a key twice, a second YAML document, and a value that its role cannot set up.
// Empty data gives DefaultHost.
func ParseHost(data []byte) (Host, error) {
	h, err := decodeHost(data)
	if err != nil {
		return Host{}, err
	}
	for _, check := range []func() error{h.Base.check, h.Docker.check, h.Cable.check, h.Ikeward.check, h.Security.check, h.Signoz.check, h.Incus.check, h.Forks.check, h.Registry.check, h.Semaphores.check} {
		if err := check(); err != nil {
			return Host{}, err
		}
	}
	return h, nil
}

// decodeHost is ParseHost without the checks, for a part of a file.
func decodeHost(data []byte) (Host, error) {
	h := DefaultHost()
	if err := decodeOne(data, &h); err != nil {
		return Host{}, err
	}
	return h, nil
}

// ReadHost reads the host's values at path on m and parses them (ParseHost). A file that does not
// exist gives DefaultHost. It resolves no guest from its own values.
func ReadHost(m effect.Machine, path string) (Host, error) {
	data, err := m.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Host{}, err
	}
	h, err := ParseHost(data)
	if err != nil {
		return Host{}, fmt.Errorf("%s: %w", path, err)
	}
	return h, nil
}

// LoadHost reads the host's values at path on m, and resolves each guest from its own values. A
// file that does not exist gives DefaultHost. A guest's file that does not read fails nothing here:
// the guest holds the reason, and Own gives it. What the guests' files ask of the VPN and the host
// cannot give fails the load (privateCheck).
func LoadHost(m effect.Machine, path string) (Host, error) {
	h, err := ReadHost(m, path)
	if err != nil {
		return Host{}, err
	}
	hostSlot, _ := h.Incus.HostSlot() // ParseHost refuses guests with no slot, so each has one
	for i, g := range h.Incus.Guests {
		h.Incus.Guests[i] = g.WithHostSlot(hostSlot).Load(m)
	}
	if err := h.privateCheck(); err != nil {
		return Host{}, err
	}
	if at := slices.IndexFunc(h.Incus.Guests, Guest.Private); at >= 0 {
		keys, err := h.privateKeys()
		if err != nil {
			return Host{}, err
		}
		h.Incus.Guests[at].pushed = string(keys)
	}
	return h, nil
}
