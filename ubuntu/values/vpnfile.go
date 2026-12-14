package values

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/zadykian/ws/internal/cablenet"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/internal/tailnet"
)

// VPNFile holds the VPN's resolver, domains and floors, which ws ubuntu host ikeward values writes
// from the secrets before the bootstrap. Root's alone, as the secrets give them.
const VPNFile = "/etc/ws/vpn.yml"

// VPN is VPNFile's form: the VPN's plain values, under the names of their inputs.
type VPN struct {
	DNS     string   `yaml:"WS_VPN_DNS,omitempty"`
	Domains []string `yaml:"WS_VPN_DOMAINS,flow,omitempty"`
	Floors  []string `yaml:"WS_VPN_FLOORS,flow,omitempty"`
}

// Empty says whether v holds no value, which leaves no file.
func (v VPN) Empty() bool { return v.DNS == "" && len(v.Domains) == 0 && len(v.Floors) == 0 }

// Check refuses a resolver that is no IPv4 address or lies in no floor, and a domain that resolved
// cannot hold. It refuses a floor that is no IPv4 range or overlaps h's own networks. A floor over the slots would pass the policy's autoApprovers, and one over the tailnet
// would drop a guest's replies to a device. An error names a key, never a value of the secrets.
func (v VPN) Check(h Host) error {
	for _, d := range v.Domains {
		if !domainName.MatchString(d) {
			return errors.New("WS_VPN_DOMAINS holds a name that is no domain's, as example.internal")
		}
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
	var floors []netip.Prefix
	for _, f := range v.Floors {
		p, err := netip.ParsePrefix(f)
		if err != nil || !p.Addr().Is4() {
			return errors.New("WS_VPN_FLOORS holds a range that is no IPv4 range, as 10.20.0.0/16")
		}
		for _, o := range own {
			if p.Overlaps(o.net) {
				return fmt.Errorf("WS_VPN_FLOORS holds a range that overlaps %s, %s", o.what, o.net)
			}
		}
		floors = append(floors, p)
	}
	if v.DNS == "" {
		return nil
	}
	dns, err := netip.ParseAddr(v.DNS)
	if err != nil || !dns.Is4() {
		return errors.New("WS_VPN_DNS is no IPv4 address")
	}
	if !slices.ContainsFunc(floors, func(f netip.Prefix) bool { return f.Contains(dns) }) {
		return errors.New("WS_VPN_DNS lies in no range of WS_VPN_FLOORS: add a range that holds it")
	}
	return nil
}
