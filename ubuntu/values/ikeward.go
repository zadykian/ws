package values

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"
)

// check refuses, where a profile is set, the values the ikeward role cannot use. The role's units
// quote the profile's path in TOML's double quotes, which a quote, a backslash or a control
// character would end or break. ikeward install refuses to run without the resolver and a domain,
// but its error names its flags, not these keys.
func (v Ikeward) check() error {
	if v.Profile == "" {
		return nil
	}
	if strings.ContainsFunc(v.Profile, func(r rune) bool { return r == '"' || r == '\\' || unicode.IsControl(r) }) {
		return fmt.Errorf("WS_IKEWARD_PROFILE %q holds a quote, a backslash or a control character, "+
			"which no profile's path takes", v.Profile)
	}
	if !path.IsAbs(v.Profile) {
		return fmt.Errorf("WS_IKEWARD_PROFILE is %s, which is not an absolute path", v.Profile)
	}
	if v.DNS == "" {
		return errors.New("a profile needs WS_IKEWARD_DNS, the remote network's resolver")
	}
	if len(v.Domains) == 0 {
		return errors.New("a profile needs at least one domain in WS_IKEWARD_DOMAINS")
	}
	return v.floorsCheck()
}
