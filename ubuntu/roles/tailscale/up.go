package tailscale

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/tailnet"
)

const (
	// secretPrefix starts an OAuth client's secret, as tailscale takes it for an exchange.
	secretPrefix = "tskey-client-" //nolint:gosec // G101: the prefix of a secret, no credential
	// keyParams make the exchange's key lasting. An OAuth client's key is ephemeral unless it says
	// not, and control deletes an ephemeral node that stays offline.
	keyParams = "?ephemeral=false&preauthorized=true"
)

// runDir is root's alone.
const runDir = "/run/ws-tailscale"

// keyFile is the key's file, which `tailscale up --auth-key=file:` reads.
const keyFile = runDir + "/authkey"

// exitRoutes are the routes that `--advertise-exit-node` adds to the node's advertised ones. A
// device picks the host as its exit node in Tailscale's app: no value turns it off, as a host does
// not know its kind.
var exitRoutes = []string{"0.0.0.0/0", "::/0"}

// Mark is the file that says a run of up held an auth key, so the tailnet's check knows that the
// node should be up. The key reaches the secrets task's run alone, which the check is not.
const Mark = "/var/lib/ws/tailscale-up"

// markText is Mark's content.
const markText = "a run of ws ubuntu host tailscale up held an auth key\n"

// AuthKeyFrom reads the OAuth client's secret from the run's env by lookup. The host's secrets task
// sets it, from fnox, and leaves it empty where the host has no client.
func AuthKeyFrom(lookup func(string) (string, bool)) string {
	key, _ := lookup(tailnet.AuthKeyVar)
	return strings.TrimSpace(key)
}

// Up joins the host to the tailnet under the tag by the OAuth client's secret, and keeps its
// settings. It joins where the node is logged out or has no tag, and sets the settings where the
// node is up under the tag with others. In a run that holds no key, it says so and plans nothing.
type Up struct {
	M   effect.Machine
	Out effect.Out
	// AuthKey is the secret, empty where the run holds none.
	AuthKey string
	// Routes are the prefixes that the node advertises to the tailnet: the host's slot's /24, then
	// the VPN's floors where the host runs one.
	Routes []string
}

// check fails where the secret is no OAuth client's, or holds a query that would replace the key's
// parameters. The error names the input alone.
func (u Up) check() error {
	if !strings.HasPrefix(u.AuthKey, secretPrefix) || strings.ContainsAny(u.AuthKey, "?&# \t\r\n") {
		return fmt.Errorf("%s is no OAuth client's secret alone: it starts %s, and holds no query", tailnet.AuthKeyVar, secretPrefix)
	}
	return nil
}

// Plan reads the node. It plans Mark where the file is missing, then one change where the node
// is not joined or holds other settings. Mark goes first, so a failed up leaves the check a node
// to fail.
func (u Up) Plan(ctx context.Context) ([]resource.Change, error) {
	if u.AuthKey == "" {
		u.Out.Say("tailscale up: the run holds no auth key, so the node stays unchanged")
		return nil, nil
	}
	if err := u.check(); err != nil {
		return nil, err
	}
	changes, err := file.File{M: u.M, Path: Mark, Content: []byte(markText), Mode: 0o644}.Plan(ctx)
	if err != nil {
		return nil, err
	}
	n, err := read(ctx, u.M)
	if err != nil {
		return nil, err
	}
	diff := n.differences(u.Routes)
	if len(diff) == 0 {
		return changes, nil
	}
	return append(changes, upNow{u: u, reasons: diff, joined: n.joined()}), nil
}

// upNow joins the node, or sets the settings of a node that is joined.
type upNow struct {
	u       Up
	reasons []string
	joined  bool
}

func (c upNow) String() string {
	return "run tailscale up, as " + strings.Join(c.reasons, ", ")
}

// Apply sets a joined node's settings, with no key. Any other node takes up, by the key in a file
// that exists while up runs. Auto-update is off by set, as up has no flag for it.
func (c upNow) Apply(ctx context.Context) error {
	if c.joined {
		return c.run(ctx, append([]string{"set", "--auto-update=false"}, c.settings()...))
	}
	// With no limit, up waits for a Running node for ever, as in an outage. It would hold the secrets'
	// lock and the night's upgrade, where a run that fails is tried again within the hour.
	err := c.withKey(ctx, func() error {
		args := append([]string{"up", "--auth-key=file:" + keyFile, "--advertise-tags=" + tailnet.HostTag, "--reset",
			"--timeout=5m"}, c.settings()...)
		return c.run(ctx, args)
	})
	if err != nil {
		return err
	}
	return c.run(ctx, []string{"set", "--auto-update=false"})
}

// run runs the client with args. An error holds the client's words with the key taken out.
func (c upNow) run(ctx context.Context, args []string) error {
	if _, err := c.u.M.Run(ctx, binary, args...); err != nil {
		return errors.New(strings.ReplaceAll(fmt.Sprintf("tailscale %s: %v", args[0], err), c.u.AuthKey, "<key>"))
	}
	return nil
}

// withKey writes the key and its parameters to keyFile, and runs f. It removes the directory
// whether f fails or not, even a file that a run killed before left there.
func (c upNow) withKey(ctx context.Context, f func() error) error {
	key := effect.SecretFile{Name: path.Base(keyFile), Data: []byte(c.u.AuthKey + keyParams)}
	return effect.WithSecretDir(ctx, c.u.M, runDir, []effect.SecretFile{key}, f)
}

// settings are the flags of `tailscale up` and of `tailscale set` alike, which hold the node's
// settings. They give no netfilter rule of tailscaled's, no DNS and no route of the tailnet's. They
// offer the host's routes, and the host as an exit node, whose masquerade is the role's table.
// tailscaled's SNAT stays on, as the client warns of an exit node without it, and writes no rule
// while netfilter is off. An empty `--advertise-routes=` takes the routes away.
func (c upNow) settings() []string {
	return []string{"--netfilter-mode=off", "--accept-dns=false", "--accept-routes=false", "--snat-subnet-routes=true",
		"--advertise-exit-node", "--advertise-routes=" + strings.Join(c.u.Routes, ",")}
}
