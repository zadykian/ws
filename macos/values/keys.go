package values

import (
	"strconv"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/cablenet"
	"github.com/zadykian/ws/internal/slot"
)

// Conf is values.yml's settings, each key's value as the file gives it, with the default of a key
// that has no line or an empty value.
type Conf struct {
	Target, Slot, Remote, RemoteSSHPort       string
	CableService, CablePort                   string
	IkewardDNS, IkewardDomains, IkewardFloors string
}

// HostSlot gives the slot that c.Slot names, the host's. ReadFleet has checked it, and an empty one
// is slot 0.
func (c Conf) HostSlot() slot.Slot {
	s, _ := slot.Parse(c.Slot)
	return s
}

// key is one of values.yml's keys: where its value goes, its check, and the form its message names.
type key struct {
	name  string
	field func(*Conf) *string
	ok    func(value string) bool
	form  string
}

// keptNames names the networks that the cable and the slots keep, for the form of
// WS_IKEWARD_FLOORS.
var keptNames = cablenet.Net.String() + " and " + slot.Range.String()

// port is the form of WS_REMOTE_SSH_PORT.
const port = "a port, 1 to 65535"

// keys is values.yml's keys in the order of the file's docs, with their checks.
var keys = []key{
	{"WS_TARGET", func(c *Conf) *string { return &c.Target },
		func(v string) bool { return v == "lan" || v == "cloud" },
		"lan or cloud: a machine on the LAN or a cloud VM"},
	{"WS_SLOT", func(c *Conf) *string { return &c.Slot }, func(v string) bool { _, ok := slot.Parse(v); return ok },
		"a number from 0 to " + strconv.Itoa(slot.Last)},
	{"WS_REMOTE", func(c *Conf) *string { return &c.Remote }, check.Name,
		"a host name or an IPv4 address"},
	{"WS_REMOTE_SSH_PORT", func(c *Conf) *string { return &c.RemoteSSHPort }, check.Port, port},
	{"WS_IKEWARD_DNS", func(c *Conf) *string { return &c.IkewardDNS }, check.IPv4,
		"the VPN's resolver, a global unicast IPv4 address inside WS_IKEWARD_FLOORS"},
	{"WS_IKEWARD_DOMAINS", func(c *Conf) *string { return &c.IkewardDomains }, check.Domains,
		"domains split by blanks, as corp.example, each once and in lower case"},
	{"WS_IKEWARD_FLOORS", func(c *Conf) *string { return &c.IkewardFloors },
		func(v string) bool { return check.Networks(v, cablenet.Net, slot.Range) },
		"IPv4 networks split by blanks, as 10.20.0.0/16, each clear of " + keptNames},
	{"WS_CABLE_SERVICE", func(c *Conf) *string { return &c.CableService }, check.CableService,
		"a network service as networksetup -listallnetworkservices prints it, no * first"},
	{"WS_CABLE_INTERFACE", func(c *Conf) *string { return &c.CablePort }, check.CablePort,
		"a port of ws's, as enp5s0: up to 15 letters, digits and ._-, no - first"},
}
