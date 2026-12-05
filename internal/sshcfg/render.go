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

// Host is one host's block, and the pattern of its guests.
type Host struct {
	// Name is the host's name: its Host, and the alias of its key in known_hosts.
	Name string
	// Tailnet is the host's address on the tailnet. Where the app lists no node of it, the address
	// is invalid, and ssh goes to Fallback alone.
	Tailnet netip.Addr
	// Fallback is where ssh goes where the tailnet does not answer, at Port: NAME.local for a
	// machine on the LAN, a cloud VM's WS_REMOTE.
	Fallback string
	Port     int
}

// User is the login of every server: root alone.
const User = "root"

// Inputs are what /etc/ws/ssh_config's text depends on.
type Inputs struct {
	// Hosts are the servers, each given a block, in name order.
	Hosts []Host
	// CldTabs is whether ssh's hosts start cld's tab restorer.
	CldTabs bool
	// Patterns are the IgnoreUnknown patterns, joined by commas.
	Patterns string
	// IdentityPub is the .pub of the key ssh offers ws, as the file names it.
	IdentityPub string
	// IdentityAgent is the socket of the agent that holds that key.
	IdentityAgent string
}

// Config returns /etc/ws/ssh_config. A host has a Match that sets its tailnet address where port
// 22 answers within a second. Then comes its Host at the fallback, then a Host for its guests,
// which ssh reaches through it. ssh keeps the first value of a setting, so the Match comes first.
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
		fmt.Fprintf(&b, "# %[1]s at its tailnet address where that answers, else at its fallback. One known_hosts entry,\n"+
			"# %[1]s's. 30 s between checks, 3 of them unanswered before ssh gives up.\n", h.Name)
		if h.Tailnet.IsValid() {
			fmt.Fprintf(&b, "Match originalhost %s exec \"nc -z -G 1 %s 22\"\n    HostName %s\n    Port 22\n",
				h.Name, h.Tailnet, h.Tailnet)
		}
		fmt.Fprintf(&b, "Host %[1]s\n    HostName %[2]s\n    Port %[3]d\n    User %[4]s\n    HostKeyAlias %[1]s\n%[5]s    ServerAliveInterval 30\n",
			h.Name, h.Fallback, h.Port, User, identityLines(in))
		if in.CldTabs {
			b.WriteString(cldLines)
		}
		fmt.Fprintf(&b, "\n# A guest of %[1]s, through it: %[1]s resolves the guest's name.\n"+
			"Host *.%[1]s\n    ProxyJump %[1]s\n    Port 22\n    User %[2]s\n%[3]s    ServerAliveInterval 30\n",
			h.Name, User, identityLines(in))
	}
	return b.String()
}

// identityLines are the lines for the key that ssh offers ws alone: the agent's key that matches
// the .pub.
func identityLines(in Inputs) string {
	return fmt.Sprintf("    IdentityFile %s\n    IdentitiesOnly yes\n    IdentityAgent \"%s\"\n",
		in.IdentityPub, in.IdentityAgent)
}

// cldLines end the host's block with the lines that start cld's tab restorer. ssh runs LocalCommand
// through the user's shell once it has connected, with %d as the Mac's home (ssh_config(5)). The
// line starts it in a Ghostty pane alone, so that macOS charges its Apple Events to Ghostty.
// Elsewhere, or without cld, it does nothing and exits 0.
const cldLines = `    # In a Ghostty pane, start cld's watcher, unless one runs, for cld restore tabs.
    PermitLocalCommand yes
    LocalCommand [ "$TERM_PROGRAM" != ghostty ] || [ ! -x %d/.local/bin/cld ] || %d/.local/bin/cld restore tabs --watch
`
