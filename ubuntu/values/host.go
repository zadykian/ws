package values

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/zadykian/ws/engine/core/effect"
)

// Host is every key of a host's file. A role that runs on the guest and the host reads the same
// section by the same name, the guest's. Each other section is the host's own.
type Host struct {
	Base     Base     `yaml:",inline"`
	Docker   Docker   `yaml:",inline"`
	Fans     Fans     `yaml:",inline"`
	Ikeward  Ikeward  `yaml:",inline"`
	Signoz   Signoz   `yaml:",inline"`
	Incus    Incus    `yaml:",inline"`
	Notify   Notify   `yaml:",inline"`
	Disks    Disks    `yaml:",inline"`
	Domain   Domain   `yaml:",inline"`
	Security Security `yaml:",inline"`
	// Forks is the fork service's bounds.
	Forks Forks `yaml:"WS_FORKS"`
	// Registry is the pull-through mirrors of the registries.
	Registry Registry `yaml:"WS_REGISTRY"`
	// Semaphores is the counts of the fork service's semaphores.
	Semaphores Semaphores `yaml:"WS_FORKS_SEMAPHORES"`
	// placer places the guests' addresses for Placed, once. Nil leaves them as loaded.
	placer func() (Host, error)
}

// Placed returns the host with each left-out guest's address placed, as a units' template that
// reads an address takes it. So a unit that reads none needs no answer from Incus.
func (h Host) Placed() (Host, error) {
	if h.placer == nil {
		return h, nil
	}
	return h.placer()
}

// WithPlacer returns h, whose Placed gives what place returns. place runs at the first call alone.
func (h Host) WithPlacer(place func() (Host, error)) Host {
	h.placer = sync.OnceValues(place)
	return h
}

// DefaultHost returns each key's default value, the guest's for a section it shares.
func DefaultHost() Host {
	d := Default()
	return Host{
		Base: d.Base, Docker: d.Docker, Fans: defaultFans(), Signoz: defaultSignoz(), Incus: defaultIncus(), Notify: defaultNotify(), Disks: defaultDisks(), Domain: defaultDomain(), Forks: defaultForks(), Registry: defaultRegistry(), Semaphores: Semaphores{},
	}
}

// defaultSignoz returns SigNoz's keys as the host's own SigNoz takes them.
func defaultSignoz() Signoz {
	return Signoz{URL: "http://127.0.0.1:3301", RetentionDays: 90, StorageCapGiB: 256, Dashboards: []string{"host", "claude"}}
}

// ParseHost returns the values that data gives over DefaultHost, each guest's left-out sizes
// filled. It refuses a key that no role of the host knows, a key twice, a second YAML document, and
// a value that its role cannot set up.
// Empty data gives DefaultHost.
func ParseHost(data []byte) (Host, error) {
	h, err := decodeHost(data)
	if err != nil {
		return Host{}, err
	}
	for i, g := range h.Incus.Guests {
		h.Incus.Guests[i] = g.withDefaults()
	}
	for _, check := range []func() error{h.Base.check, h.Docker.check, h.Fans.check, h.Signoz.check, h.Incus.check, h.Notify.check, h.Disks.check, h.Domain.check, h.Forks.check, h.Registry.check, h.Semaphores.check, h.sharesCheck} {
		if err := check(); err != nil {
			return Host{}, err
		}
	}
	return h, nil
}

// decodeHost is ParseHost without the checks, for a part of a file.
func decodeHost(data []byte) (Host, error) {
	if err := vpnKeysCheck(data); err != nil {
		return Host{}, err
	}
	h := DefaultHost()
	if err := decodeOne(data, &h); err != nil {
		return Host{}, err
	}
	return h, nil
}

// ReadHost reads the host's values at path on m as ParseHost does. A file that does not exist gives
// DefaultHost. It resolves no guest from its own values.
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

// FileError is a refusal of LoadHost over a value that another file than the host's holds, as a
// guest's. Mend says how to mend it, and names each file that holds it.
type FileError struct {
	Err  error
	Mend string
}

func (e *FileError) Error() string { return e.Err.Error() }

// Unwrap returns the refusal.
func (e *FileError) Unwrap() error { return e.Err }

// LoadHost reads the host's values at path on m, with the VPN's of VPNFile where WS_VPN_ENABLED is
// true, and resolves each guest from its own values. A file that does not exist gives DefaultHost.
// A VPN's file without a resolver, a domain or a floor fails the load. A guest's file that does not
// read fails nothing here: the guest holds the reason, and Own gives it. A guest's file that holds
// WS_KEYS, the upgrades' switch or the VPN's keys, which the host writes, fails the load, as does
// WS_REVIEW in two guests. Each guest's copy takes the host's WS_KEYS and switch, after the VPN's
// resolver and domains on a host whose VPN is on. The guest named review takes WS_REVIEW where its
// file sets none, and its copy takes that key last. A refusal over another file than the host's is
// a FileError.
func LoadHost(m effect.Machine, path string) (Host, error) {
	h, err := ReadHost(m, path)
	if err != nil {
		return Host{}, err
	}
	if h.Ikeward.VPN {
		vpn, err := readVPN(m)
		if err != nil {
			return Host{}, &FileError{Err: err, Mend: "remove " + VPNFile +
				", and run ws ubuntu host setup --secrets, which writes it again from the secrets"}
		}
		h.Ikeward.DNS, h.Ikeward.Domains, h.Ikeward.Floors = vpn.DNS, vpn.Domains, vpn.Floors
	}
	for i, g := range h.Incus.Guests {
		h.Incus.Guests[i] = g.Load(m)
	}
	if err := h.vpnCheck(); err != nil {
		return Host{}, err
	}
	if err := h.keysCheck(); err != nil {
		return Host{}, err
	}
	if err := h.reviewCheck(); err != nil {
		return Host{}, err
	}
	keys, err := h.resolverKeys()
	if err != nil {
		return Host{}, err
	}
	logins, err := h.loginKeys()
	if err != nil {
		return Host{}, err
	}
	for i, g := range h.Incus.Guests {
		h.Incus.Guests[i].pushed = keys + logins + h.nightlyUpgrades()
		h.Incus.Guests[i].rootKeys = h.Security.LoginKeys().AuthorizedKeys()
		if g.pushesReview {
			h.Incus.Guests[i].pushed += reviewKey
		}
	}
	return h, nil
}
