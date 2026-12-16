package values

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/zadykian/ws/engine/core/check"
)

// Domain is the keys of the hosts' names and their certificates. A host's zone is HOST.WS_DOMAIN,
// which Caddy serves, HOST being its name.
type Domain struct {
	Name string `yaml:"WS_DOMAIN"`
	// ACMEDirectory is the directory of the CA that signs a host's certificate.
	ACMEDirectory string `yaml:"WS_ACME_DIRECTORY"`
}

// defaultDomain is the maintainer's public domain, and Let's Encrypt.
func defaultDomain() Domain {
	return Domain{Name: "zadykian.work", ACMEDirectory: "https://acme-v02.api.letsencrypt.org/directory"}
}

// check refuses a name that is no public domain in lower case, as it reaches Caddy's site and
// the public record. The Caddyfile holds the directory with no quotes, so a URL that Go would escape,
// for a blank, a quote or a brace, is refused too.
func (d Domain) check() error {
	if !check.Name(d.Name) || !strings.Contains(d.Name, ".") || d.Name != strings.ToLower(d.Name) {
		return fmt.Errorf("WS_DOMAIN %q is not a domain of two or more labels in lower case, with no dot at its end", d.Name)
	}
	u, err := url.Parse(d.ACMEDirectory)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.String() != d.ACMEDirectory {
		return fmt.Errorf("WS_ACME_DIRECTORY %q is not https://HOST[:PORT]/PATH, with no user, query or fragment", d.ACMEDirectory)
	}
	return nil
}
