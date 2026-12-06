package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/tailnet"
)

const (
	// secretPrefix starts an OAuth client's secret, as tailscale takes it for an exchange.
	secretPrefix = "tskey-client-" //nolint:gosec // G101: the prefix of a secret, no credential
	// keyParams make the exchange's key lasting. An OAuth client's key is ephemeral unless it says
	// not, and control deletes an ephemeral node that stays offline.
	keyParams = "?ephemeral=false&preauthorized=true"
)

// runDir is where the key's file goes for one run: in /run, where only root may enter.
const runDir = "/run/ws-tailscale"

// keyFile is the key's file, which `tailscale up --auth-key=file:` reads.
const keyFile = runDir + "/authkey"

// AuthKeyFrom reads the OAuth client's secret from the run's env by lookup, and says whether the
// run holds one. The host's secrets task sets it, from fnox, and empty where the host has no client.
func AuthKeyFrom(lookup func(string) (string, bool)) (string, bool) {
	key, _ := lookup(AuthKeyVar)
	key = strings.TrimSpace(key)
	return key, key != ""
}

// Up joins the host to the tailnet under the tag by the OAuth client's secret, and keeps its
// settings. It joins where the node is logged out or has no tag, and sets the settings where the
// node is up under the tag with others. In a run that holds no key, it says so and plans nothing.
type Up struct {
	M   effect.Machine
	Out effect.Out
	// AuthKey is the secret, empty where the run holds none.
	AuthKey string
	// Routes is the prefix that the node advertises to the tailnet, the host's slot, and empty where
	// the host has none.
	Routes string
}

// check fails where the secret is no OAuth client's, or holds a query that would replace the key's
// parameters. The error names the input alone.
func (u Up) check() error {
	if !strings.HasPrefix(u.AuthKey, secretPrefix) || strings.ContainsAny(u.AuthKey, "?&# \t\r\n") {
		return fmt.Errorf("%s is no OAuth client's secret alone: it starts %s, and holds no query", AuthKeyVar, secretPrefix)
	}
	return nil
}

// Plan reads the node. It returns one change where the node is not joined or holds other settings.
func (u Up) Plan(ctx context.Context) ([]resource.Change, error) {
	if u.AuthKey == "" {
		u.Out.Say("tailscale up: the run holds no auth key, so the node stays as it is")
		return nil, nil
	}
	if err := u.check(); err != nil {
		return nil, err
	}
	n, err := read(ctx, u.M)
	if err != nil {
		return nil, err
	}
	diff := n.differences(u.Routes)
	if len(diff) == 0 {
		return nil, nil
	}
	return []resource.Change{upNow{u: u, reasons: diff, joined: n.joined()}}, nil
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
	err := c.withKey(ctx, func() error {
		args := append([]string{"up", "--auth-key=file:" + keyFile, "--advertise-tags=" + tailnet.HostTag, "--reset"}, c.settings()...)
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
func (c upNow) withKey(ctx context.Context, f func() error) (err error) {
	m := c.u.M
	defer func() {
		_, rmErr := m.RunRoot(ctx, "rm", "-rf", "--", runDir)
		err = errors.Join(err, rmErr)
	}()
	if err := m.Mkdir(runDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if err := m.Chmod(runDir, 0o700); err != nil {
		return err
	}
	if err := m.WriteRootFile(keyFile, []byte(c.u.AuthKey+keyParams), 0o600); err != nil {
		return err
	}
	return f()
}

// settings are the flags of `tailscale up` and of `tailscale set` alike, which hold the node's
// settings. They give no netfilter rule of tailscaled's, no DNS and no route of the tailnet's. They
// offer the host's own route with no masquerade. An empty `--advertise-routes=` takes a route away.
func (c upNow) settings() []string {
	return []string{"--netfilter-mode=off", "--accept-dns=false", "--accept-routes=false", "--snat-subnet-routes=false",
		"--advertise-routes=" + c.u.Routes}
}
