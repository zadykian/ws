// Package sshcfg holds the text of /etc/ws/ssh_config and the reading of an ssh_config file's
// Include, IgnoreUnknown and own Host lines, all pure.
package sshcfg

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/resource/file"
)

// Host is one server's block.
type Host struct {
	// Name is the server's name: its Host, and the alias of its key in known_hosts.
	Name string
	// Addr is the tunnel's end, the server's address on it.
	Addr netip.Addr
}

// User is the login of every server: root alone.
const User = "root"

// Inputs are what /etc/ws/ssh_config's text depends on.
type Inputs struct {
	// Hosts are the servers, each given a block, in name order.
	Hosts []Host
	// Patterns are the IgnoreUnknown patterns, joined by commas.
	Patterns string
	// IdentityPub is the .pub of the key ssh offers ws, as the file names it.
	IdentityPub string
	// IdentityAgent is the socket of the agent that holds that key.
	IdentityAgent string
}

// Config returns /etc/ws/ssh_config: a Host for each server, at the tunnel's end. The tunnel is the one
// address a server has, whichever way the Mac is connected. Port 22 is the server's own, whatever
// a Host * of the user's sets.
func Config(in Inputs) string {
	var b strings.Builder
	fmt.Fprintf(&b, `%s

# Only Apple's ssh knows UseKeychain. ssh keeps the first IgnoreUnknown it reads, this one, so it
# carries the patterns of ~/.ssh/config's own too: run mise -C /opt/ws/macos bootstrap
# again after a change to those.
IgnoreUnknown %s

`, file.Header("#"), in.Patterns)
	hosts := slices.SortedFunc(slices.Values(in.Hosts), func(a, b Host) int { return cmp.Compare(a.Name, b.Name) })
	for i, h := range hosts {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, `# %[1]s through the tunnel. One known_hosts entry, %[1]s's. 30 s between checks, 3 of them unanswered
# before ssh gives up.
Host %[1]s
    HostName %[2]s
    Port 22
    User %[3]s
    HostKeyAlias %[1]s
%[4]s    ServerAliveInterval 30
`, h.Name, h.Addr, User, identityLines(in))
	}
	return b.String()
}

// identityLines are the lines for the key that ssh offers ws alone: the agent's key that matches
// the .pub.
func identityLines(in Inputs) string {
	return fmt.Sprintf("    IdentityFile %s\n    IdentitiesOnly yes\n    IdentityAgent \"%s\"\n",
		in.IdentityPub, in.IdentityAgent)
}
