package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// devLink is the host's end of the link to a device, a namespace of addresses that no network
	// routes (ubuntu/roles/caddy/README.md#the-ports).
	devLink = "ws-ci0"
	// devLinkAt is the host's address on that link.
	devLinkAt = "192.0.2.1"
)

// linkRule is ufw's rule that lets HTTPS in on the device's link, as on tailscale0.
var linkRule = []string{"allow", "in", "on", devLink, "to", "any", "port", caddyPort, "proto", "tcp"}

// caddySocket matches a socket of Caddy's in ss's list.
var caddySocket = regexp.MustCompile(regexp.QuoteMeta(`"caddy"`))

// listensAlone holds where Caddy listens on every address's 444 alone, and on no UDP.
func listensAlone(ctx context.Context) error {
	sockets, err := lines(ctx, caddySocket, "ss", "-Hlntp")
	if err != nil {
		return err
	}
	var local []string
	for _, socket := range sockets {
		if fields := strings.Fields(socket); len(fields) > 3 {
			local = append(local, fields[3])
		} else {
			local = append(local, "")
		}
	}
	slices.Sort(local)
	if err := e2e.Equal(strings.Join(local, " "), "*:"+caddyPort); err != nil {
		return fmt.Errorf("Caddy's TCP sockets: %w", err)
	}
	return lacks(caddySocket, "ss", "-Hlnup")(ctx)
}

// adminAsk asks Caddy's admin API for its config, on its socket.
var adminAsk = []string{"curl", "--silent", "--output", "/dev/null", "--max-time", "5",
	"--unix-socket", "/run/caddy/admin.sock", "http://localhost/config/"}

// adminKept holds where the admin API answers root on its socket, and no other user than Caddy's.
func adminKept(ctx context.Context) error {
	if err := e2e.Run(ctx, adminAsk...).Exits(0); err != nil {
		return err
	}
	return e2e.Run(ctx, append([]string{"runuser", "-u", "nobody", "--"}, adminAsk...)...).Refused()
}

// httpsRule holds where one rule of ufw names Caddy's port, and lets it in on tailscale0 alone.
func httpsRule(ctx context.Context) error {
	rules, err := lines(ctx, regexp.MustCompile(`(^ufw allow| port) `+caddyPort+`([ /]|$)`), "ufw", "show", "added")
	if err != nil {
		return err
	}
	if err := e2e.Equal(len(rules), 1); err != nil {
		return fmt.Errorf("ufw's rules of port %s: %w, of %q", caddyPort, err, rules)
	}
	if want := "ufw allow in on tailscale0 to any port " + caddyPort + " proto tcp "; !strings.Contains(rules[0], want) {
		return fmt.Errorf("ufw's rule of port %s is %q, want one with %q", caddyPort, rules[0], want)
	}
	return nil
}

// mainRefused holds where the host opens Caddy's port at the bridge address, and main does not. A
// TLS probe would fail at Caddy's handshake too, as a URL of an address sends no name.
func mainRefused(ctx context.Context) error {
	open := "exec 3<>/dev/tcp/" + bridgeAt + "/" + caddyPort
	if err := e2e.Run(ctx, "timeout", "5", "bash", "-c", open).Exits(0); err != nil {
		return err
	}
	if err := e2e.Run(ctx, inMain("true")...).Exits(0); err != nil {
		return err
	}
	return e2e.Run(ctx, inMain("timeout", "5", "bash", "-c", open)...).Refused()
}

// mainNoUI holds where main's request for SigNoz's UI by its name, with no check of the certificate,
// gets no answer.
func (c caddy) mainNoUI(ctx context.Context) error {
	if err := e2e.Run(ctx, inMain("true")...).Exits(0); err != nil {
		return err
	}
	name := "signoz." + c.zone
	return e2e.Run(ctx, inMain("curl", "--silent", "--insecure", "--output", "/dev/null", "--max-time", "5",
		"--connect-to", "::"+bridgeAt+":"+caddyPort, "https://"+name+"/"+readyz)...).Refused()
}

// tableLoaded holds where the role's table is in force for the tailnet's link, and its unit enabled.
func tableLoaded(ctx context.Context) error {
	enabled, err := said(ctx, "systemctl", "is-enabled", "ws-caddy-ports.service")
	if err != nil {
		return err
	}
	if err := e2e.Equal(enabled, "enabled"); err != nil {
		return fmt.Errorf("ws-caddy-ports.service: %w", err)
	}
	return holds(regexp.MustCompile(`iifname "tailscale0" .* dport `+regexp.QuoteMeta("{ 443, 1024-65535 } redirect to :444")+`$`),
		"nft", "list", "table", "ip", "ws_caddy")(ctx)
}

// plug makes the device's link, and lets HTTPS in on it as ufw does on tailscale0.
func plug(ctx context.Context) error {
	for _, args := range [][]string{
		{"ip", "netns", "add", "ws-dev"},
		{"ip", "link", "add", devLink, "type", "veth", "peer", "name", "ws-ci1"},
		{"ip", "link", "set", "ws-ci1", "netns", "ws-dev"},
		{"ip", "addr", "add", devLinkAt + "/30", "dev", devLink},
		{"ip", "link", "set", devLink, "up"},
		{"ip", "netns", "exec", "ws-dev", "ip", "addr", "add", "192.0.2.2/30", "dev", "ws-ci1"},
		{"ip", "netns", "exec", "ws-dev", "ip", "link", "set", "ws-ci1", "up"},
		append([]string{"ufw"}, linkRule...),
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// device is a case that holds where the device gets code from https://main.ZONE:PORT at the host's
// end of the link. 000 is no answer.
func (c caddy) device(code, port string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := said(ctx, "ip", "netns", "exec", "ws-dev", "curl", "--silent", "--output", "/dev/null",
			"--write-out", "%{http_code}", "--max-time", "5", "--resolve", "main."+c.zone+":"+port+":"+devLinkAt,
			"--cacert", stagingRoots, c.url("main:"+port, ""))
		if err != nil {
			return err
		}
		if got != code {
			return fmt.Errorf("%s gave the device %s, not %s", c.url("main:"+port, ""), got, code)
		}
		return nil
	}
}

// loadPorts loads the role's own file for the device's link, as a second table.
func loadPorts(ctx context.Context) error {
	b, err := os.ReadFile("/usr/local/lib/ws/caddy/ports.nft")
	if err != nil {
		return err
	}
	table := strings.ReplaceAll(strings.ReplaceAll(string(b), "tailscale0", devLink), "ws_caddy", "ws_caddy_ci")
	if err := (e2e.Cmd{Args: []string{"nft", "-f", "-"}, Stdin: strings.NewReader(table)}).Run(ctx).Exits(0); err != nil {
		return err
	}
	return holds(regexp.MustCompile(regexp.QuoteMeta(`iifname "`+devLink+`"`)), "nft", "list", "table", "ip", "ws_caddy_ci")(ctx)
}

// published holds where Caddy takes a port that a container of the host publishes on every address.
func (c caddy) published(ctx context.Context) error {
	if err := e2e.Run(ctx, "docker", "run", "--detach", "--rm", "--name", "ws-ci-published",
		"--publish", "0.0.0.0:18082:80", alpine, "sleep", "300").Exits(0); err != nil {
		return err
	}
	if err := holds(regexp.MustCompile(regexp.QuoteMeta("0.0.0.0:18082")), "docker", "port", "ws-ci-published")(ctx); err != nil {
		return err
	}
	return c.device("502", "18082")(ctx)
}
