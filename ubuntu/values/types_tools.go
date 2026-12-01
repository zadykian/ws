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

// Ikeward is roles/ikeward's keys, a host's own: no guest holds or reaches the VPN.
type Ikeward struct {
	// Profile is the IKEv2 profile's .p12 file. Empty, the role does nothing.
	Profile string `yaml:"WS_IKEWARD_PROFILE"`
	// DNS is the remote network's resolver, and Domains the domains whose names go to it alone.
	DNS     string   `yaml:"WS_IKEWARD_DNS"`
	Domains []string `yaml:"WS_IKEWARD_DOMAINS"`
	// Floors are the ranges kept off the uplink from boot on.
	Floors []string `yaml:"WS_IKEWARD_FLOORS"`
}

// IkewardGuest is a guest's keys of the VPN. The host reads the switch and the peers from the
// guest's own file, and writes the resolver and the domains into the copy that it pushes.
type IkewardGuest struct {
	// Private is WS_PRIVATE_NETWORK: the guest reaches the VPN's networks, its floors, through the
	// host. One guest of a host at most takes it.
	Private bool `yaml:"WS_PRIVATE_NETWORK"`
	// PrivateDNS and PrivateDomains are the host's WS_IKEWARD_DNS and WS_IKEWARD_DOMAINS, which the
	// host adds to that guest's pushed values for its resolver.
	PrivateDNS     string   `yaml:"WS_PRIVATE_DNS"`
	PrivateDomains []string `yaml:"WS_PRIVATE_DOMAINS"`
	// ForwardFrom are the tunnel addresses of that guest's WireGuard peers that the host sends to
	// the VPN's floors as it sends the guest.
	ForwardFrom []string `yaml:"WS_IKEWARD_FORWARD_FROM"`
}

// Cable is roles/cable's keys.
type Cable struct {
	// Port is the cable's port. Empty, the role sets up no cable.
	Port string `yaml:"WS_CABLE_PORT"`
}

// Security is roles/security's keys of a host's own.
type Security struct {
	// MacKey is the Mac key's SHA-256 fingerprint, as ssh-keygen -l prints it: the one key that
	// logs in as root. Empty, the lockout guard fails.
	MacKey string `yaml:"WS_SECURITY_MAC_KEY"`
}

// Address is the server's address on the cable, fixed with the Mac's end: 10.77.0.1/30.
func (Cable) Address() netip.Prefix {
	return cablenet.ServerPrefix()
}
