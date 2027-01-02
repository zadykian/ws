package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// pullBound bounds a pull of the image, which waits on Docker's registry.
const pullBound = 5 * time.Minute

// firewall checks sshd's and ufw's rules, and tailscaled.
func firewall(t *testing.T) {
	t.Helper()
	e2e.Check(t, "sshd takes keys alone", keysAlone)
	e2e.Check(t, "sshd takes 32 sessions on one login", holds(regexp.MustCompile(`^maxsessions 32$`),
		"sshd", "-T", "-C", "user=root,host=h,addr=127.0.0.1"))
	e2e.Check(t, "ufw is on, denying what comes in and allowing what goes out", matches(2,
		regexp.MustCompile(`Status: active|Default: deny \(incoming\), allow \(outgoing\)`), "ufw", "status", "verbose"))
	e2e.Check(t, "ufw lets SSH in", holds(regexp.MustCompile(`^22/tcp +ALLOW`), "ufw", "status"))
	e2e.Check(t, "ufw lets Tailscale's UDP port in", holds(regexp.MustCompile(`^41641/udp +ALLOW`), "ufw", "status"))
	e2e.Check(t, "tailscaled runs and joins no node, as the runner holds no tailnet's secret", loggedOut)
	e2e.Check(t, "the host forwards IPv4 and IPv6, for the exit node", forwardsBoth)
	e2e.Check(t, "ufw routes what comes in by tailscale0 out by any link", holds(
		regexp.MustCompile(`^ufw route allow in on tailscale0( comment '[^']*')?$`), "ufw", "show", "added"))
	e2e.Check(t, "the exit node's masquerade is in force, and its unit enabled", exitTable)
	// ufw's added rules leave out a source of any, so a rule reads `allow in on docker0 to ADDRESS`.
	e2e.Check(t, "ufw lets Docker's networks ask the resolver", holds(
		regexp.MustCompile(regexp.QuoteMeta("ufw allow in on docker0 to 172.17.0.1 port 53")), "ufw", "show", "added"))
	e2e.Check(t, "ufw lets Docker's networks send OTLP to the collector's socket", holds(
		regexp.MustCompile(`docker0.*172\.17\.0\.1.*4317`), "ufw", "show", "added"))
}

// keysAlone holds where sshd takes keys alone for root, and no command or CA of keys lets another
// in.
func keysAlone(ctx context.Context) error {
	want := []string{"authorizedkeyscommand none", "authorizedprincipalscommand none",
		"passwordauthentication no", "trustedusercakeys none"}
	got, err := lines(ctx, regexp.MustCompile(`^(passwordauthentication no|(authorizedkeyscommand|authorizedprincipalscommand|trustedusercakeys) none)$`),
		"sshd", "-T", "-C", "user=root,host=h,addr=127.0.0.1")
	if err != nil {
		return err
	}
	slices.Sort(got)
	return e2e.Equal(strings.Join(got, ", "), strings.Join(want, ", "))
}

// loggedOut holds where tailscaled runs and waits for a login. tailscale status's own exit is not
// read, as the shell's pipe into grep did not read it.
func loggedOut(ctx context.Context) error {
	if err := e2e.Run(ctx, "systemctl", "is-active", "--quiet", "tailscaled").Exits(0); err != nil {
		return err
	}
	r := e2e.Run(ctx, "tailscale", "status", "--json")
	var status struct{ BackendState string }
	if err := json.Unmarshal([]byte(r.Stdout), &status); err != nil {
		return errors.Join(fmt.Errorf("tailscale status --json: %w", err), r.Exits(0))
	}
	return e2e.Equal(status.BackendState, "NeedsLogin")
}

// forwardsBoth holds where the kernel forwards both families, as the tailscale role's sysctl file says.
func forwardsBoth(ctx context.Context) error {
	return errors.Join(prints(ctx, "1", "cat", "/proc/sys/net/ipv4/ip_forward"),
		prints(ctx, "1", "cat", "/proc/sys/net/ipv6/conf/all/forwarding"))
}

// exitTable holds where the tailscale role's unit is enabled, and its table masquerades what comes
// in by tailscale0. What leaves by the guests' link or the VPN's keeps its source.
func exitTable(ctx context.Context) error {
	if err := prints(ctx, "enabled", "systemctl", "is-enabled", "ws-tailscale-exit.service"); err != nil {
		return err
	}
	return holds(regexp.MustCompile(regexp.QuoteMeta(`iifname "tailscale0" oifname != { "ikeward0", "incusbr0" } masquerade`)+`$`),
		"nft", "list", "table", "inet", "ws_tailscale")(ctx)
}

// containers checks that Docker runs a container that resolves a name.
func containers(t *testing.T) {
	t.Helper()
	e2e.Must(t, "docker pulls the image", func(ctx context.Context) error {
		return e2e.Cmd{Args: []string{"docker", "pull", "-q", alpine}, Bound: pullBound}.Run(ctx).Exits(0)
	})
	e2e.Check(t, "a container resolves a name through the bridge", ran("docker", "run", "--rm", alpine, "nslookup", "example.com"))
}

// value gives the value of the first line of a YAML text that sets key, at any depth.
func value(text, key string) (string, bool) {
	for line := range strings.Lines(text) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+": "); ok {
			return v, true
		}
	}
	return "", false
}

// valueIs holds where the command exits 0 and its YAML sets each key to the value beside it.
func valueIs(ctx context.Context, args []string, pairs ...string) error {
	text, err := text(ctx, args...)
	if err != nil {
		return err
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		got, ok := value(text, pairs[i])
		if !ok {
			return fmt.Errorf("%s sets no %s", strings.Join(args, " "), pairs[i])
		}
		if err := e2e.Equal(got, pairs[i+1]); err != nil {
			return fmt.Errorf("%s's %s: %w", strings.Join(args, " "), pairs[i], err)
		}
	}
	return nil
}

// pool checks Incus's pool and bridge, which the units made, each by the keys ws declares.
func (r *runner) pool(t *testing.T) {
	t.Helper()
	e2e.Check(t, "Incus's pool is ZFS, on the loop device", func(ctx context.Context) error {
		return valueIs(ctx, []string{"incus", "storage", "show", "ws"}, "driver", "zfs", "volatile.initial_source", r.loop)
	})
	e2e.Check(t, "34 the pool's vdev takes ashift 12 or more", ashift)
	e2e.Check(t, "the bridge is managed, at .1 of slot 2", func(ctx context.Context) error {
		if err := valueIs(ctx, []string{"incus", "network", "show", "incusbr0"}, "managed", "true"); err != nil {
			return err
		}
		return prints(ctx, "10.99.16.1/21", "incus", "network", "get", "incusbr0", "ipv4.address")
	})
}

// bridge checks what the guests' bridge and profile hold, and what the host loads for them.
func bridge(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the bridge holds no ACL, as each NIC holds its own", lacks(
		regexp.MustCompile(`security\.acls`), "incus", "network", "show", "incusbr0"))
	e2e.Check(t, "the profile ws holds no proxy, as each guest holds its own", lacks(
		regexp.MustCompile(`otlp:`), "incus", "profile", "show", "ws"))
	e2e.Check(t, "the image of the guests is imported", holds(
		regexp.MustCompile(`ws-ubuntu-26\.04`), "incus", "image", "list", "--format", "csv"))
	e2e.Check(t, "the guests' way out is loaded", ran("nft", "list", "table", "ip", "ws_guest_out"))
	e2e.Check(t, "ufw lets the guests' DHCP in on the bridge", holds(
		regexp.MustCompile(`allow in on incusbr0 .*port 67`), "ufw", "show", "added"))
	e2e.Check(t, "8 ufw holds no allow that ws's roles do not open", noStrayRules)
	e2e.Check(t, "nothing loads br_netfilter", lacks(regexp.MustCompile(`^br_netfilter`), "lsmod"))
}
