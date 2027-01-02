package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// The real machine's check 8: the host opens to the network what ws's roles open, and nothing
// else listens where the network reaches it.

var (
	// ufwAllow matches a rule of ufw's that lets something in or through.
	ufwAllow = regexp.MustCompile(`^ufw (allow|route allow)`)
	// rolesAllow match the rules that the roles open: SSH, Tailscale's port, DHCP on the bridge,
	// Docker's networks to the resolver and OTLP, and the tailnet to Caddy. They route the tailnet
	// to the guests and the VPN, and out by any link for the exit node.
	rolesAllow = []*regexp.Regexp{
		regexp.MustCompile(`ufw allow (22/tcp|in on incusbr0 .*port 67|in on (docker0|br-\+) to [0-9.]+ port (53|4317)|` +
			`in on tailscale0 to any port 444 proto tcp( |$)|41641/udp)`),
		regexp.MustCompile(`ufw route allow (in on incusbr0|in on tailscale0( out on (incusbr0|ikeward0))?( comment '[^']*')?$)`),
	}
)

// noStrayRules holds where each allow of ufw's is a role's.
func noStrayRules(ctx context.Context) error {
	rules, err := lines(ctx, ufwAllow, "ufw", "show", "added")
	if err != nil {
		return err
	}
	var stray []string
	for _, rule := range rules {
		if !rolesAllow[0].MatchString(rule) && !rolesAllow[1].MatchString(rule) {
			stray = append(stray, rule)
		}
	}
	if len(stray) > 0 {
		return fmt.Errorf("ufw allows what no role opens: %q", stray)
	}
	return nil
}

// noExposure holds where no socket listens on every address or on the uplink's. SSH, the DHCP
// client and tailscaled's UDP port may. So may Caddy's 444, which ufw opens on tailscale0 alone,
// and avahi's mDNS. A socket on a bridge's address, as Incus's dnsmasq or the collector's, is the
// bridge's. It runs past Caddy's cases, whose tidy removes the container that they publish.
func noExposure(ctx context.Context) error {
	route, err := text(ctx, "ip", "-4", "route", "show", "default")
	if err != nil {
		return err
	}
	fields := strings.Fields(route)
	if len(fields) < 5 {
		return fmt.Errorf("the default route names no device: %q", route)
	}
	addr, err := text(ctx, "ip", "-4", "-o", "addr", "show", "dev", fields[4])
	if err != nil {
		return err
	}
	uplink := ""
	if fields := strings.Fields(addr); len(fields) > 3 {
		uplink, _, _ = strings.Cut(fields[3], "/")
	}
	sockets, err := text(ctx, "ss", "-Hlntup")
	if err != nil {
		return err
	}
	var exposed []string
	for line := range strings.Lines(sockets) {
		if socket := exposedSocket(line, uplink); socket != "" {
			exposed = append(exposed, socket)
		}
	}
	if len(exposed) > 0 {
		return fmt.Errorf("these listen beyond SSH, Tailscale, Caddy and avahi: %q", exposed)
	}
	return nil
}

// exposedSocket gives the protocol and address of a line of ss -Hlntup whose socket the network
// reaches, past those that ws opens, or "" for another.
func exposedSocket(line, uplink string) string {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return ""
	}
	proto, local := fields[0], fields[4]
	cut := strings.LastIndex(local, ":")
	if cut < 0 {
		return ""
	}
	host, port := local[:cut], local[cut+1:]
	switch {
	case proto == "udp" && port == "41641",
		proto == "tcp" && port == "444" && strings.Contains(line, `users:(("caddy"`),
		proto == "udp" && port == "5353" && strings.Contains(line, `users:(("avahi-daemon"`),
		port == "22", port == "68":
		return ""
	case host == "*", host == "0.0.0.0", host == "[::]", host == uplink:
		return proto + " " + local
	}
	return ""
}

func TestExposedSocket(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ line, want string }{
		{`tcp LISTEN 0 4096 0.0.0.0:22 0.0.0.0:* users:(("sshd",pid=1,fd=3))`, ""},
		{`udp UNCONN 0 0 0.0.0.0:41641 0.0.0.0:* users:(("tailscaled",pid=2,fd=4))`, ""},
		{`tcp LISTEN 0 4096 *:444 *:* users:(("caddy",pid=3,fd=5))`, ""},
		{`tcp LISTEN 0 4096 *:443 *:* users:(("caddy",pid=3,fd=5))`, "tcp *:443"},
		{`tcp LISTEN 0 4096 *:444 *:* users:(("nginx",pid=3,fd=5))`, "tcp *:444"},
		{`udp UNCONN 0 0 0.0.0.0:5353 0.0.0.0:* users:(("avahi-daemon",pid=4,fd=12))`, ""},
		{`tcp LISTEN 0 4096 [::]:8080 [::]:* users:(("app",pid=5,fd=6))`, "tcp [::]:8080"},
		{`tcp LISTEN 0 4096 192.0.2.7:9000 0.0.0.0:* users:(("app",pid=5,fd=6))`, "tcp 192.0.2.7:9000"},
		{`tcp LISTEN 0 4096 10.99.16.1:53 0.0.0.0:* users:(("dnsmasq",pid=6,fd=7))`, ""},
		{`tcp LISTEN 0 4096 127.0.0.53%lo:53 0.0.0.0:* users:(("systemd-resolve",pid=7,fd=8))`, ""},
	} {
		if got := exposedSocket(c.line, "192.0.2.7"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.line, got, c.want)
		}
	}
}
