package values

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/cablenet"
)

// domainName is a name that resolved's Domains= takes after its ~: labels of letters, digits and
// dashes, split by dots.
var domainName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*\.?$`)

// check refuses a resolver or a domain that the guest's drop-in of resolved could not hold. The
// host writes both, from its own values.
func (v IkewardGuest) check() error {
	if v.PrivateDNS != "" {
		if ip, err := netip.ParseAddr(v.PrivateDNS); err != nil || !ip.Is4() {
			return fmt.Errorf("WS_PRIVATE_DNS %q is not an IPv4 address", v.PrivateDNS)
		}
	}
	for _, d := range v.PrivateDomains {
		if !domainName.MatchString(d) {
			return fmt.Errorf("WS_PRIVATE_DOMAINS holds %q, which is no domain's name", d)
		}
	}
	return nil
}

// FloorPrefixes are WS_IKEWARD_FLOORS as prefixes, each masked, or none without a profile, as the
// role is then off. check has refused a floor that is no IPv4 prefix.
func (v Ikeward) FloorPrefixes() []netip.Prefix {
	if v.Profile == "" {
		return nil
	}
	var floors []netip.Prefix
	for _, f := range v.Floors {
		if p, err := netip.ParsePrefix(f); err == nil {
			floors = append(floors, p.Masked())
		}
	}
	return floors
}

// floorsCheck refuses a floor that is no IPv4 range, as the guests' ACL, routes and table name each.
func (v Ikeward) floorsCheck() error {
	for _, f := range v.Floors {
		if p, err := netip.ParsePrefix(f); err != nil || !p.Addr().Is4() {
			return fmt.Errorf("WS_IKEWARD_FLOORS holds %q, which is no IPv4 range, as 10.20.0.0/16", f)
		}
	}
	return nil
}

// Private reports whether the guest's own values on the host take WS_PRIVATE_NETWORK.
func (g Guest) Private() bool { return g.own != nil && g.own.Ikeward.Private }

// PrivateGuest returns the guest that takes WS_PRIVATE_NETWORK, and whether one does. The host's
// load refuses a second.
func (i Incus) PrivateGuest() (Guest, bool) {
	at := slices.IndexFunc(i.Guests, Guest.Private)
	if at < 0 {
		return Guest{}, false
	}
	return i.Guests[at], true
}

// privateCheck refuses what the guests' own files ask of the VPN and the host cannot give. A guest
// whose file did not read holds its reason, which GuestTunnels gives.
func (h Host) privateCheck() error {
	var private []string
	for _, g := range h.Incus.Guests {
		if g.own == nil {
			continue
		}
		if err := g.privateCheck(); err != nil {
			return err
		}
		if g.Private() {
			private = append(private, g.Name)
		}
	}
	switch len(private) {
	case 0:
		return nil
	case 1:
		return h.privateHostCheck(private[0])
	}
	return fmt.Errorf("WS_PRIVATE_NETWORK is on in %s: one guest of a host reaches the VPN", strings.Join(private, " and "))
}

// privateCheck refuses the keys that the guest's own file holds and the host writes, and peers that
// the guest cannot forward.
func (g Guest) privateCheck() error {
	own := g.own.Ikeward
	if own.PrivateDNS != "" || len(own.PrivateDomains) > 0 {
		return fmt.Errorf("%s holds WS_PRIVATE_DNS or WS_PRIVATE_DOMAINS, which the host writes into the guest's copy alone: take them out", g.File())
	}
	for _, a := range own.ForwardFrom {
		if ip, err := netip.ParseAddr(a); err != nil || !ip.Is4() {
			return fmt.Errorf("%s: WS_IKEWARD_FORWARD_FROM holds %q, which is not an IPv4 address", g.File(), a)
		}
		if !slices.ContainsFunc(g.own.Tunnel.Peers, func(p TunnelPeer) bool { return p.Address == a }) {
			return fmt.Errorf("%s: WS_IKEWARD_FORWARD_FROM holds %s, which is no peer's address in WS_TUNNEL_PEERS", g.File(), a)
		}
	}
	if len(own.ForwardFrom) > 0 && !own.Private {
		return fmt.Errorf("%s lists WS_IKEWARD_FORWARD_FROM without WS_PRIVATE_NETWORK: only the guest that reaches the VPN sends its peers there", g.File())
	}
	return nil
}

// privateHostCheck refuses a host that cannot give the guest name the VPN's networks. It needs a
// profile and a floor, no floor over the guests' own nets, and a resolver that a floor holds.
func (h Host) privateHostCheck(name string) error {
	floors := h.Ikeward.FloorPrefixes()
	switch {
	case h.Ikeward.Profile == "":
		return fmt.Errorf("%s takes WS_PRIVATE_NETWORK, and the host has no WS_IKEWARD_PROFILE: it runs no VPN to reach", name)
	case len(floors) == 0:
		return fmt.Errorf("%s takes WS_PRIVATE_NETWORK, and WS_IKEWARD_FLOORS is empty: the floors are the ranges it reaches", name)
	}
	own := []struct {
		what string
		net  netip.Prefix
	}{
		{"the bridge's subnet", netip.MustParsePrefix(h.Incus.BridgeSubnet())},
		{"the tunnel's slots", netip.MustParsePrefix(tunnelSlots)},
		{"the cable's subnet", cablenet.Net},
	}
	for _, f := range floors {
		for _, o := range own {
			if f.Overlaps(o.net) {
				return fmt.Errorf("WS_IKEWARD_FLOORS holds %s, which overlaps %s, %s: a guest would reach it through the VPN", f, o.what, o.net)
			}
		}
	}
	dns, err := netip.ParseAddr(h.Ikeward.DNS)
	if err != nil || !slices.ContainsFunc(floors, func(f netip.Prefix) bool { return f.Contains(dns) }) {
		return fmt.Errorf("WS_IKEWARD_DNS %s lies in no range of WS_IKEWARD_FLOORS: %s could not reach the resolver", h.Ikeward.DNS, name)
	}
	if err := (IkewardGuest{PrivateDomains: h.Ikeward.Domains}).check(); err != nil {
		return errors.New(strings.Replace(err.Error(), "WS_PRIVATE_DOMAINS", "WS_IKEWARD_DOMAINS", 1))
	}
	return nil
}

// privateKeys are the host's resolver and domains, as the keys that the guest of
// WS_PRIVATE_NETWORK reads from its copy of its own file.
func (h Host) privateKeys() ([]byte, error) {
	return yaml.Marshal(struct {
		DNS     string   `yaml:"WS_PRIVATE_DNS"`
		Domains []string `yaml:"WS_PRIVATE_DOMAINS,flow,omitempty"`
	}{h.Ikeward.DNS, h.Ikeward.Domains})
}

// PushedKeys are the keys that the host adds to the guest's own file in the guest's copy. The
// guest of WS_PRIVATE_NETWORK takes the VPN's resolver and domains, and another guest none.
// privateCheck refuses both keys in the own file, so neither stands twice.
func (g Guest) PushedKeys() string { return g.pushed }

// Pushed is the guest's copy of its own file: the file's mapping with keys at its end. It goes
// through the mapping, not the text, as keys written after a flow mapping or a document's end
// would fall outside it. A file that holds no mapping goes unchanged, for the guest's load to judge.
func Pushed(own []byte, keys string) []byte {
	var doc, add yaml.Node
	if len(keys) == 0 || decodeOne(own, &doc) != nil || yaml.Unmarshal([]byte(keys), &add) != nil ||
		len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || len(add.Content) != 1 {
		return own
	}
	doc.Content[0].Content = append(doc.Content[0].Content, add.Content[0].Content...)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if enc.Encode(&doc) != nil || enc.Close() != nil {
		return own
	}
	return out.Bytes()
}
