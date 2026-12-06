package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// dropSecrets takes name's key out of the secrets, by the hostname that ssh gives. Where it reads
// none, has no fnox key or skips the secrets, byHand is the user's line to drop it by hand.
func dropSecrets(c *cobra.Command, p enginecli.Env, name string, skip bool) (byHand string, err error) {
	ctx, m := c.Context(), p.Machine
	home := p.Getenv("HOME")
	if home == "" {
		return "", errors.New("HOME is not set: known_hosts has no place")
	}
	what := "the secrets key and deploy key of " + name + "'s hostname"
	if skip {
		return fmt.Sprintf("By hand: remove skipped the secrets: drop %s from the secrets' recipients and deploy keys",
			what), nil
	}
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return "", err
	}
	if _, err := m.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("By hand: this Mac has no fnox key, %s: from a Mac that has one, drop %s from the "+
			"secrets' recipients and deploy keys", keyFile, what), nil
	} else if err != nil {
		return "", fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	keys := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile}
	hostname := hostnameOfHost(c, p, name)
	if hostname == "" {
		return fmt.Sprintf("By hand: ssh gave no hostname of %s, as it is down or known_hosts holds no key of it: where add "+
			"ran for it, drop the secrets key and deploy key of its hostname from the secrets' recipients and deploy keys",
			name), nil
	}
	if err := keys.DropHost(ctx, name, hostname); err != nil {
		return "", fmt.Errorf("%w: remove drops %s's key from the secrets by git, gh and the Nano, or leaves "+
			"it to you by --skip-secrets", err, name)
	}
	return "", nil
}

// hostnameOfHost is the hostname that the host name gives by ssh, empty where ssh cannot reach it
// within ten seconds or without a prompt, or the answer names no profile. BatchMode leaves a host
// that known_hosts does not hold unasked, as the answer picks the label to drop.
func hostnameOfHost(c *cobra.Command, p enginecli.Env, name string) string {
	out, err := p.Machine.Run(c.Context(), "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", name, "hostname")
	hostname := strings.TrimSpace(string(out))
	if err != nil || secrets.CheckHostname(hostname) != nil {
		return ""
	}
	return hostname
}
