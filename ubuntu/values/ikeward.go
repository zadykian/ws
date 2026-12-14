package values

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"
)

// check refuses a profile's path that the ikeward role cannot use. The role's units quote it in
// TOML's double quotes, which a quote, a backslash or a control character would end or break.
func (v Ikeward) check() error {
	if v.Profile == "" {
		return nil
	}
	if strings.ContainsFunc(v.Profile, func(r rune) bool { return r == '"' || r == '\\' || unicode.IsControl(r) }) {
		return fmt.Errorf("WS_IKEWARD_PROFILE %q holds a quote, a backslash or a control character", v.Profile)
	}
	if !path.IsAbs(v.Profile) {
		return fmt.Errorf("WS_IKEWARD_PROFILE is %s, which is not an absolute path", v.Profile)
	}
	return nil
}

// needs refuses a profile without the VPN's values that the secrets give. ikeward install refuses
// to run without the resolver and a domain, but its error names its flags, not these inputs. Every
// guest's resolved takes both. The resolver lies in a floor (VPN.Check), so a profile takes a floor
// too, as the guests and the tailnet reach the floors alone.
func (v Ikeward) needs() error {
	switch {
	case v.Profile == "":
		return nil
	case v.DNS == "":
		return errors.New("a profile needs WS_VPN_DNS in the secrets, the remote network's resolver, " +
			"in a range of WS_VPN_FLOORS")
	case len(v.Domains) == 0:
		return errors.New("a profile needs at least one domain in WS_VPN_DOMAINS, in the secrets")
	}
	return nil
}
