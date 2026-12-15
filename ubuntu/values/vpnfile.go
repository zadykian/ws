package values

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect"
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

// Check refuses a VPN without a resolver, a domain or a floor. Every guest's resolved takes the
// first two, and the guests and the tailnet reach the floors alone. It refuses a resolver that is no
// IPv4 address or lies in no floor, and a domain that resolved cannot hold. It refuses a floor that
// is no IPv4 range or overlaps h's own networks. A floor over the slots would pass the policy's
// autoApprovers, and one over the tailnet would drop a guest's replies to a device. An error names
// a key, never a value of the secrets.
func (v VPN) Check(h Host) error {
	switch {
	case v.DNS == "":
		return errors.New("the VPN needs WS_VPN_DNS in the secrets, the remote network's resolver, " +
			"in a range of WS_VPN_FLOORS")
	case len(v.Domains) == 0:
		return errors.New("the VPN needs at least one domain in WS_VPN_DOMAINS, in the secrets")
	case len(v.Floors) == 0:
		return errors.New("the VPN needs at least one range in WS_VPN_FLOORS, in the secrets")
	}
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
			return errors.New("WS_VPN_FLOORS holds a range that is no IPv4 range, as 192.0.2.0/24")
		}
		for _, o := range own {
			if p.Overlaps(o.net) {
				return fmt.Errorf("WS_VPN_FLOORS holds a range that overlaps %s, %s", o.what, o.net)
			}
		}
		floors = append(floors, p)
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

// readVPN reads VPNFile on m, and checks it again for h, as a hand may have changed it since the
// task wrote it. A file that does not exist gives no value, and the VPN is off.
func readVPN(m effect.Machine, h Host) (VPN, error) {
	data, err := m.ReadFile(VPNFile)
	if errors.Is(err, fs.ErrNotExist) {
		return VPN{}, nil
	}
	if err != nil {
		return VPN{}, err
	}
	var v VPN
	if err := decodeOne(data, &v); err != nil {
		return VPN{}, fmt.Errorf("%s: %w", VPNFile, unquoted(err))
	}
	if err := v.Check(h); err != nil {
		return VPN{}, fmt.Errorf("%s: %w", VPNFile, err)
	}
	return v, nil
}

// unquoted gives err with each line of a type error that quotes a value's start cut to its line
// number. A line that names an unknown key holds no value, and stays.
func unquoted(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return err
	}
	lines := make([]string, len(te.Errors))
	for i, e := range te.Errors {
		lines[i] = e
		if at, _, ok := strings.Cut(e, ": cannot unmarshal"); ok {
			lines[i] = at + ": a value of the wrong form"
		}
	}
	return fmt.Errorf("yaml: unmarshal errors:\n  %s", strings.Join(lines, "\n  "))
}

// vpnKeys are the keys of the VPN's plain values under either name, each with its input's.
var vpnKeys = map[string]string{
	"WS_IKEWARD_DNS": "WS_VPN_DNS", "WS_IKEWARD_DOMAINS": "WS_VPN_DOMAINS", "WS_IKEWARD_FLOORS": "WS_VPN_FLOORS",
	"WS_VPN_DNS": "WS_VPN_DNS", "WS_VPN_DOMAINS": "WS_VPN_DOMAINS", "WS_VPN_FLOORS": "WS_VPN_FLOORS",
}

// vpnKeysCheck refuses a key of the VPN's plain values in the host's own file, and names the input
// that holds its value. Text that holds no mapping is the decode's to judge.
func vpnKeysCheck(data []byte) error {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	pairs := doc.Content[0].Content
	for i := 0; i+1 < len(pairs); i += 2 {
		if input, ok := vpnKeys[pairs[i].Value]; ok {
			return fmt.Errorf("%s is a value of the secrets: take it out, and set %s there "+
				"by fnox set %s --provider age", pairs[i].Value, input, input)
		}
	}
	return nil
}
