package values

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// domainName is a name that resolved's Domains= takes after its ~.
var domainName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*\.?$`)

// check refuses a resolver or a domain that the guest's drop-in of resolved could not hold. The
// host writes both, from the secrets, so an error quotes neither.
func (v IkewardGuest) check() error {
	if v.DNS != "" {
		if ip, err := netip.ParseAddr(v.DNS); err != nil || !ip.Is4() {
			return errors.New("WS_VPN_DNS is no IPv4 address")
		}
	}
	for _, d := range v.Domains {
		if !domainName.MatchString(d) {
			return errors.New("WS_VPN_DOMAINS holds a name that is no domain's, as example.internal")
		}
	}
	return nil
}

// FloorPrefixes are the floors as prefixes, each masked, or none where the VPN is off. The load has
// refused a floor that is no IPv4 prefix.
func (v Ikeward) FloorPrefixes() []netip.Prefix {
	if !v.On() {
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

// vpnCheck refuses the VPN's keys that a guest's own file names and the host writes, whatever their
// values, each guest's at once. A guest whose file did not read holds its reason, which Own gives.
func (h Host) vpnCheck() error {
	var errs []error
	for _, g := range h.Incus.Guests {
		if g.namesVPN {
			err := fmt.Errorf("%s holds WS_VPN_DNS or WS_VPN_DOMAINS, which the host writes: take them out", g.File())
			errs = append(errs, &FileError{Err: err, Mend: "edit " + g.File() + " by hand"})
		}
	}
	return errors.Join(errs...)
}

// resolverKeys are the host's resolver and domains, as the keys that every guest reads from its
// copy of its own file. A host whose VPN is off gives none.
func (h Host) resolverKeys() (string, error) {
	if !h.Ikeward.On() {
		return "", nil
	}
	keys, err := yaml.Marshal(struct {
		DNS     string   `yaml:"WS_VPN_DNS"`
		Domains []string `yaml:"WS_VPN_DOMAINS,flow,omitempty"`
	}{h.Ikeward.DNS, h.Ikeward.Domains})
	return string(keys), err
}

// PushedKeys are the keys that the host adds to the guest's own file in the guest's copy. Every
// guest takes the host's WS_KEYS and its switch of the upgrades, and on a host whose VPN is on, the
// VPN's resolver and domains. The host's load refuses the four in the own file. The guest named
// review takes WS_REVIEW where its file sets none.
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
