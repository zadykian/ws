package networks

import (
	"strings"

	"github.com/zadykian/ws/engine/core/resource/file"
)

// resolverHeader is the first line of the files in /etc/resolver that ws writes, by which a run
// knows them for its own.
const resolverHeader = "# " + file.Mark + ": ws macos networks, from WS_RESOLVERS."

// resolverText is /etc/resolver/DOMAIN: a nameserver line for each address (resolver(5)).
func resolverText(addresses []string) string {
	return resolverHeader + "\n" + "nameserver " + strings.Join(addresses, "\nnameserver ") + "\n"
}

// resolver is one pair of WS_RESOLVERS, DOMAIN=ADDRESS[,ADDRESS...].
type resolver struct {
	Domain    string
	Addresses []string
}

// resolvers splits WS_RESOLVERS, which values checked.
func resolvers(list string) []resolver {
	var rs []resolver
	for _, pair := range strings.Fields(list) {
		domain, addresses, _ := strings.Cut(pair, "=")
		rs = append(rs, resolver{domain, strings.Split(addresses, ",")})
	}
	return rs
}
