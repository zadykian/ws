package values

import (
	"bytes"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/cablenet"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/internal/tailnet"
)

// domainName is a name that resolved's Domains= takes after its ~.
var domainName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*\.?$`)

// check refuses a resolver or a domain that the guest's drop-in of resolved could not hold. The
// host writes both, from its own values.
func (v IkewardGuest) check() error {
	if v.DNS != "" {
		if ip, err := netip.ParseAddr(v.DNS); err != nil || !ip.Is4() {
			return fmt.Errorf("WS_IKEWARD_DNS %q is not an IPv4 address", v.DNS)
		}
	}
	for _, d := range v.Domains {
		if !domainName.MatchString(d) {
			return fmt.Errorf("WS_IKEWARD_DOMAINS holds %q, which is no domain's name", d)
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

// floorsCheck refuses a floor that is no IPv4 range, as the guests' ACL, routes and table name
// each.
func (v Ikeward) floorsCheck() error {
	for _, f := range v.Floors {
		if p, err := netip.ParsePrefix(f); err != nil || !p.Addr().Is4() {
			return fmt.Errorf("WS_IKEWARD_FLOORS holds %q, which is no IPv4 range, as 10.20.0.0/16", f)
		}
	}
	return nil
}

// ViaHost reports whether the guest's own values on the host take WS_IKEWARD_VIA_HOST.
func (g Guest) ViaHost() bool { return g.own != nil && g.own.Ikeward.ViaHost }

// ViaHostGuest returns the guest that takes WS_IKEWARD_VIA_HOST, and whether one does. The host's
// load refuses a second.
func (i Incus) ViaHostGuest() (Guest, bool) {
	at := slices.IndexFunc(i.Guests, Guest.ViaHost)
	if at < 0 {
		return Guest{}, false
	}
	return i.Guests[at], true
}

// privateCheck refuses what the guests' own files ask of the VPN and the host cannot give. A guest
// whose file did not read holds its reason, which Own gives.
func (h Host) privateCheck() error {
	var private []string
	for _, g := range h.Incus.Guests {
		if g.own == nil {
			continue
		}
		if err := g.privateCheck(); err != nil {
			return err
		}
		if g.ViaHost() {
			private = append(private, g.Name)
		}
	}
	switch len(private) {
	case 0:
		return h.relayCheck()
	case 1:
		return h.privateHostCheck(private[0])
	}
	return fmt.Errorf("WS_IKEWARD_VIA_HOST is on in %s: keep it on in one guest alone", strings.Join(private, " and "))
}

// privateCheck refuses the keys that the guest's own file holds and the host writes.
func (g Guest) privateCheck() error {
	own := g.own.Ikeward
	if own.DNS != "" || len(own.Domains) > 0 {
		return fmt.Errorf("%s holds WS_IKEWARD_DNS or WS_IKEWARD_DOMAINS, which the host writes: take them out", g.File())
	}
	return nil
}

// privateHostCheck refuses a host that cannot give the guest name the VPN's networks.
func (h Host) privateHostCheck(name string) error {
	switch {
	case h.Ikeward.Profile == "":
		return fmt.Errorf("%s takes WS_IKEWARD_VIA_HOST, but the host has no WS_IKEWARD_PROFILE: set one, or turn the key off", name)
	case len(h.Ikeward.FloorPrefixes()) == 0:
		return fmt.Errorf("%s takes WS_IKEWARD_VIA_HOST, but WS_IKEWARD_FLOORS is empty: list the ranges it reaches through the VPN", name)
	}
	return h.relayCheck()
}

// relayCheck refuses the floors that a host with a profile advertises, where one overlaps its own
// networks or none holds the resolver. A floor over the slots would pass the policy's
// autoApprovers, and one over the tailnet would drop a guest's replies to a device.
func (h Host) relayCheck() error {
	floors := h.Ikeward.FloorPrefixes()
	if len(floors) == 0 {
		return nil
	}
	own := []struct {
		what string
		net  netip.Prefix
	}{
		{"the bridge's subnet", netip.MustParsePrefix(h.Incus.BridgeSubnet())},
		{"the hosts' slots", slot.Range},
		{"the cable's subnet", cablenet.Net},
		{"the tailnet's range", tailnet.Range},
	}
	for _, f := range floors {
		for _, o := range own {
			if f.Overlaps(o.net) {
				return fmt.Errorf("WS_IKEWARD_FLOORS holds %s, which overlaps %s, %s", f, o.what, o.net)
			}
		}
	}
	dns, err := netip.ParseAddr(h.Ikeward.DNS)
	if err != nil || !slices.ContainsFunc(floors, func(f netip.Prefix) bool { return f.Contains(dns) }) {
		return fmt.Errorf("WS_IKEWARD_DNS %s lies in no range of WS_IKEWARD_FLOORS: add a range that holds it", h.Ikeward.DNS)
	}
	return nil
}

// resolverKeys are the host's resolver and domains, as the keys that every guest reads from its
// copy of its own file, or none on a host with no profile.
func (h Host) resolverKeys() (string, error) {
	if h.Ikeward.Profile == "" {
		return "", nil
	}
	keys, err := yaml.Marshal(struct {
		DNS     string   `yaml:"WS_IKEWARD_DNS"`
		Domains []string `yaml:"WS_IKEWARD_DOMAINS,flow,omitempty"`
	}{h.Ikeward.DNS, h.Ikeward.Domains})
	return string(keys), err
}

// PushedKeys are the keys that the host adds to the guest's own file in the guest's copy. On a host
// with a profile, every guest takes the VPN's resolver and domains, and the host's load refuses
// both keys in the own file. The guest named review takes WS_REVIEW where its file sets none.
func (g Guest) PushedKeys() string { return g.pushed }

// Pushed is the guest's copy of its own file: the file's mapping with keys at its end. It goes
// through the mapping, not the text, as keys written after a flow mapping or a document's end would
// fall outside it. A file missing, empty or null gives the keys alone. Another that holds no mapping
// goes unchanged, for the guest's load to judge.
func Pushed(own []byte, keys string) []byte {
	var doc, add yaml.Node
	if len(keys) == 0 || decodeOne(own, &doc) != nil || yaml.Unmarshal([]byte(keys), &add) != nil || len(add.Content) != 1 {
		return own
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind == yaml.ScalarNode && doc.Content[0].Tag == "!!null" {
		return []byte(keys)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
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
