// Package ssh reads the text of /etc/ws/ssh_config, which ssh's units write, and checks it as ssh
// reads it. The text has a Host for each host, at the tailnet or its public address. A server's name
// reaches its guest main, and a pattern its other guests.
package ssh

import (
	"fmt"

	"github.com/zadykian/ws/internal/sshcfg"
)

// names is the Host of each host, its server's name, and the pattern of its guests.
func names(hosts []sshcfg.Host) []string {
	out := make([]string, 0, 3*len(hosts))
	for _, h := range hosts {
		out = append(out, sshcfg.HostOf(h.Name), h.Name, guestPattern(h))
	}
	return out
}

func guestPattern(h sshcfg.Host) string { return "*." + h.Name }

// ownHost stops where a Host of the user's own config names a host or its guests. The line is
// counted in ~/.ssh/config as it stands.
func ownHost(text string, hosts []sshcfg.Host) error {
	if own := sshcfg.OwnHosts(text, names(hosts)...); len(own) > 0 {
		return fmt.Errorf("line %d of ~/.ssh/config, %s, sets its own values for %s: remove it",
			own[0].Line, own[0].Text, own[0].Names)
	}
	return nil
}
