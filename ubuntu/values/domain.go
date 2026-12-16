package values

import (
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/check"
)

// Domain is the key of the hosts' names. A host's zone is HOST.WS_DOMAIN, which Caddy serves, HOST
// being its name.
type Domain struct {
	Name string `yaml:"WS_DOMAIN"`
}

// defaultDomain is the maintainer's public domain.
func defaultDomain() Domain { return Domain{Name: "zadykian.work"} }

// check refuses a name that is no public domain in lower case, as it reaches Caddy's site and
// dnsmasq's flags.
func (d Domain) check() error {
	if check.Name(d.Name) && strings.Contains(d.Name, ".") && d.Name == strings.ToLower(d.Name) {
		return nil
	}
	return fmt.Errorf("WS_DOMAIN %q is not a domain of two or more labels in lower case, with no dot at its end", d.Name)
}
