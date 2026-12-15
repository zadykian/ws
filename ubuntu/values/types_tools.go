package values

import (
	"net/netip"

	"github.com/zadykian/ws/internal/cablenet"
)

// Zed is roles/zed's keys.
type Zed struct {
	// Nofile is the soft limit of open files for root's logins. Zed's server busy-loops past
	// 1024 (ubuntu/roles/zed/README.md).
	Nofile int `yaml:"WS_ZED_NOFILE"`
}

// Nvidia is roles/nvidia's keys.
type Nvidia struct {
	// GPU is a guest's switch for the host's NVIDIA card. The host reads it from the guest's own
	// file and gives the guest the card. In a container, the role then installs the userspace
	// alone. A host's own file takes no such key.
	GPU bool `yaml:"WS_NVIDIA_GPU"`
}

// Ikeward is roles/ikeward's keys, a host's own: no guest runs the VPN.
type Ikeward struct {
	// VPN is the host's switch of the VPN, on by default. On, the secrets' WS_VPN_P12 turns the
	// VPN on (On). A second host of the same certificate turns it off, as one gives one address.
	VPN bool `yaml:"WS_VPN"`
	// DNS is the remote network's resolver, and Domains the domains whose names go to it alone.
	// Floors are the ranges kept off the uplink from boot on. LoadHost reads the three from
	// VPNFile where VPN is true, and the host's own file holds none.
	DNS     string   `yaml:"-"`
	Domains []string `yaml:"-"`
	Floors  []string `yaml:"-"`
}

// IkewardGuest is a guest's keys of the VPN, which the host writes into the copy that it pushes.
type IkewardGuest struct {
	// DNS and Domains are the host's resolver and domains, which a host whose VPN is on adds
	// to every guest's pushed values.
	DNS     string   `yaml:"WS_VPN_DNS"`
	Domains []string `yaml:"WS_VPN_DOMAINS"`
}

// Cable is roles/cable's keys.
type Cable struct {
	// Interface is the cable's interface on the server. Empty, the role sets up no cable.
	Interface string `yaml:"WS_CABLE_INTERFACE"`
}

// Security is roles/security's keys of a host's own.
type Security struct {
	// MacKeyFingerprint is the Mac key's SHA-256 fingerprint, as ssh-keygen -l prints it: the one key
	// that logs in as root. Empty, the lockout guard fails.
	MacKeyFingerprint string `yaml:"WS_SECURITY_MAC_KEY_FINGERPRINT"`
}

// Address is the server's address on the cable, fixed, as the Mac's end is.
func (Cable) Address() netip.Prefix {
	return cablenet.ServerPrefix()
}

// Review is a guest's WS_REVIEW: the bounds of the reviewer's rounds. The guest that takes it
// hosts the reviewer, one guest of a host at most.
type Review struct {
	// Parallel is the most rounds that run at once on the host. The rest wait in line.
	Parallel int `yaml:"parallel"`
	// Rounds is a pull request's rounds, and Exchanges the replies a thread takes, past which the
	// reviewer asks the maintainer.
	Rounds    int `yaml:"rounds"`
	Exchanges int `yaml:"exchanges"`
}
