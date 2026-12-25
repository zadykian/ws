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

// Host is one host's blocks, and the pattern of its guests.
type Host struct {
	// Name is the server's name: the Host of its guest main, and of the host as HostOf(Name).
	Name string
	// Tailnet is the host's address on the tailnet. Where the app lists no node of it, the address
	// is invalid, and ssh goes to Fallback alone.
	Tailnet netip.Addr
	// Fallback is where ssh goes where the tailnet does not answer, at Port: the server's
	// WS_PUBLIC_ADDRESS, a home router's or a cloud VM's.
	Fallback string
	Port     int
}

// shared are the lines that end each block, by which later sessions ride one login. %C takes in the address
// and port, so no two paths share a connection. ssh gives up on a silent server after 180 s, as output
// that waited on a sleeping Mac may come 120 s after the wake.
const shared = `    ControlMaster auto
    ControlPersist 30m
    ControlPath ` + Sockets + `/%C
    ServerAliveInterval 30
    ServerAliveCountMax 5
`

// HostPrefix starts the Mac's name for a server's host, as host.NAME.
const HostPrefix = "host."

// HostOf is the Mac's name for the host of the server name: its Host, and the alias of its key in
// known_hosts. The server's name alone reaches its guest MainGuest.
func HostOf(name string) string { return HostPrefix + name }

// MainGuest is the guest that the server's name alone reaches, where the work happens.
const MainGuest = "main"

// ReviewGuest is the reviewer's guest, which a host runs beside MainGuest by default.
const ReviewGuest = "review"

// User is the login of every server: root alone.
const User = "root"

// Inputs are what /etc/ws/ssh_config's text depends on.
type Inputs struct {
	// Hosts are the servers, each given a block, in name order.
	Hosts []Host
	// Patterns are the IgnoreUnknown patterns, joined by commas.
	Patterns string
	// IdentityPubs are the .pubs of the keys that ssh offers ws, as the file names them.
	IdentityPubs []string
	// IdentityAgent is the socket of the agent that holds those keys, and AgentLaunch the command
	// that starts a dead one.
	IdentityAgent, AgentLaunch string
	// Await is the command that holds a session while another one logs in to the same machine, with
	// ssh's tokens and the shell's variables.
	Await string
}

// Config returns File's text. ssh reaches a host at its tailnet address where port 22 answers
// within a second, and else at its public address and port. It reaches the server's name and each guest through
// the host. ssh keeps the first value of a setting, so a host's Match and Host come before its
// guests'.
func Config(in Inputs) string {
	var b strings.Builder
	fmt.Fprintf(&b, `%s

# Only Apple's ssh knows UseKeychain. ssh keeps the first IgnoreUnknown it reads, this one, so it
# carries the patterns of ~/.ssh/config's own too: run mise -C /opt/ws/macos bootstrap
# again after a change to those.
IgnoreUnknown %s

`, file.Header("#"), in.Patterns)
	hosts := slices.SortedFunc(slices.Values(in.Hosts), func(a, b Host) int { return cmp.Compare(a.Name, b.Name) })
	if len(hosts) > 0 {
		b.WriteString("# The first session to a machine logs in, and later ones ride it, until 30 minutes after the\n" +
			"# last ends. ssh -O exit NAME ends it now, with every session on it.\n\n")
		fmt.Fprintf(&b, "# This Match sets nothing: it starts the keys' agent where it is dead, before ssh asks it.\n"+
			"Match originalhost %s exec \"%s\"\n\n", namesOf(hosts), in.AgentLaunch)
	}
	for i, h := range hosts {
		if i > 0 {
			b.WriteString("\n")
		}
		host := HostOf(h.Name)
		fmt.Fprintf(&b, "# %[1]s at its tailnet address where that answers, else at its public one. Its key is\n"+
			"# known_hosts' alone, under %[1]s: ssh takes no unknown one. No jump, as %[1]s\n"+
			"# matches *.%[2]s too. 30 s between checks, 5 of them unanswered before ssh gives up.\n", host, h.Name)
		if h.Tailnet.IsValid() {
			fmt.Fprintf(&b, "%s%s 22\"\n    HostName %s\n    Port 22\n",
				tailnetMatch(h.Name), h.Tailnet, h.Tailnet)
		}
		fmt.Fprintf(&b, "Host %[1]s\n    HostName %[2]s\n    Port %[3]d\n    User %[4]s\n    HostKeyAlias %[1]s\n"+
			"    StrictHostKeyChecking yes\n    UserKnownHostsFile ~/.ssh/known_hosts\n    ProxyJump none\n"+
			"%[5]s%[6]s",
			host, strings.ToLower(h.Fallback), h.Port, User, identityLines(in), shared)
		fmt.Fprintf(&b, "\n# %[1]s is its guest %[2]s, through %[3]s.\n"+
			"Host %[1]s\n    HostName %[2]s.%[1]s\n    ProxyJump %[3]s\n    Port 22\n    User %[4]s\n%[5]s%[6]s",
			h.Name, MainGuest, host, User, identityLines(in), shared)
		fmt.Fprintf(&b, "\n# A guest of %[1]s, through %[2]s, which resolves the guest's name.\n"+
			"Host *.%[1]s\n    ProxyJump %[2]s\n    Port 22\n    User %[3]s\n%[4]s%[5]s",
			h.Name, host, User, identityLines(in), shared)
	}
	if len(hosts) > 0 {
		// The shell drops its own words too, and ends by true: ssh stops on a command that a signal ends.
		fmt.Fprintf(&b, "\n# This Match sets nothing: it holds a session while another one logs in to the same machine, for\n"+
			"# 60 s at most, as ssh makes the socket only after the login. It stands below the blocks, whose\n"+
			"# address, port and jump make %%C.\n"+
			"Match originalhost %s exec \"exec 2>/dev/null; %s; true\"\n", namesOf(hosts), in.Await)
	}
	return b.String()
}

// TailnetOf reads from text, Config's, the tailnet address that ssh tries first for the server
// name's host. The zero Addr says that ssh goes to the public address alone.
func TailnetOf(text, name string) netip.Addr {
	_, rest, _ := strings.Cut(text, tailnetMatch(name))
	addr, _, _ := strings.Cut(rest, " ")
	a, _ := netip.ParseAddr(addr)
	return a
}

// tailnetMatch is the Match line of the server name's host, up to the tailnet address it tries.
func tailnetMatch(name string) string {
	return "Match originalhost " + HostOf(name) + " exec \"nc -z -G 1 "
}

// namesOf is the pattern list of every name that the hosts' blocks serve.
func namesOf(hosts []Host) string {
	var names []string
	for _, h := range hosts {
		names = append(names, HostOf(h.Name), h.Name, "*."+h.Name)
	}
	return strings.Join(names, ",")
}

// identityLines are the lines for the keys that ssh offers ws alone: those of the agent's that
// match a .pub. ssh offers the ones that the agent lists, whichever they are.
func identityLines(in Inputs) string {
	var b strings.Builder
	for _, pub := range in.IdentityPubs {
		fmt.Fprintf(&b, "    IdentityFile %s\n", pub)
	}
	fmt.Fprintf(&b, "    IdentitiesOnly yes\n    IdentityAgent \"%s\"\n", in.IdentityAgent)
	return b.String()
}
