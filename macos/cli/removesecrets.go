package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"filippo.io/age"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// newFleetPage says how to give the fleet a new key by hand, which a removal that left the secrets
// owes it: the removed host keeps the fleet key.
const newFleetPage = "macos/roles/secrets/README.md#a-new-fleet-key-by-hand"

// skipByHand is the way out of a removal that the secrets stop.
const skipByHand = "run remove --skip-secrets and do by hand what it prints, a new fleet key included"

// dropSecrets takes name's key out of the secrets, by the hostname that ssh gives, and its guests'
// signing keys off GitHub. Then it gives the fleet a new key that each server of stays is sent.
// Where it reads no hostname, has no fnox key or skips the secrets, byHand holds the user's lines
// to finish by hand.
func dropSecrets(c *cobra.Command, p enginecli.Env, name string, skip bool, stays values.Fleet) (byHand []string, err error) {
	ctx, m := c.Context(), p.Machine
	home := p.Getenv("HOME")
	if home == "" {
		return nil, errors.New("HOME is not set")
	}
	what := "the secrets key and deploy key of " + name + "'s hostname"
	signing := fmt.Sprintf("and each signing key titled GUEST@%s at https://github.com/settings/keys. Then give "+
		"the fleet a new key, which %s keeps: see %s", name, name, newFleetPage)
	if skip {
		return []string{fmt.Sprintf("By hand: remove skipped the secrets: drop %s from the secrets' recipients and "+
			"deploy keys, %s", what, signing)}, nil
	}
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return nil, err
	}
	if _, err := m.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return []string{fmt.Sprintf("By hand: this Mac has no fnox key, %s: from a Mac that has one, drop %s from "+
			"the secrets' recipients and deploy keys, %s", keyFile, what, signing)}, nil
	} else if err != nil {
		return nil, fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	keys := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile}
	if hostname := hostnameOfHost(c, p, name); hostname == "" {
		byHand = append(byHand, fmt.Sprintf("By hand: ssh gave no hostname of %s: where add ran for it, drop the "+
			"secrets key and deploy key of its hostname from the secrets' recipients and deploy keys", name))
	} else if err := keys.DropHost(ctx, name, hostname); err != nil {
		return nil, fmt.Errorf("%w: mend it, or %s", err, skipByHand)
	}
	signingByHand, err := secrets.DropSigningKeys(ctx, m, c.OutOrStdout(), name)
	if err != nil {
		return nil, fmt.Errorf("%w: mend it, or %s", err, skipByHand)
	}
	byHand = append(byHand, signingByHand...)
	// The host keeps the fleet key, which opens the shared values: the rest of the fleet takes a new
	// one before it lands.
	unreached, err := keys.Rotate(ctx, macAge(c.ErrOrStderr()), name, sendFleet(m, stays), stays.Names())
	if err != nil {
		return nil, fmt.Errorf("%w: mend it, or %s", err, skipByHand)
	}
	for _, s := range unreached {
		byHand = append(byHand, fmt.Sprintf("By hand: %s took no new fleet key, and opens no shared value once it "+
			"lands: run ws macos servers enroll --server %s", s, s))
	}
	return byHand, nil
}

// sendFleet sends a server of fleet the fleet's identities as enroll does, but asks nothing: ssh
// reaches a host that known_hosts holds alone.
func sendFleet(m effect.Machine, fleet values.Fleet) secrets.Send {
	return func(ctx context.Context, server string, ids []*age.X25519Identity) error {
		s, _ := fleet.Server(server)
		r, err := reachOf(s, "", 0)
		if err != nil {
			return err
		}
		r.target = append([]string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o",
			"ConnectTimeout=10"}, r.target...)
		return sealFleet(ctx, m, r, ids...)
	}
}

// hostnameOfHost is the hostname that name's host gives by ssh: empty where ssh cannot reach it
// without a prompt, or where the answer names no profile. BatchMode leaves a host that known_hosts
// does not hold unasked, as the answer picks the label to drop.
func hostnameOfHost(c *cobra.Command, p enginecli.Env, name string) string {
	out, err := p.Machine.Run(c.Context(), "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
		sshcfg.HostOf(name), "hostname")
	hostname := strings.TrimSpace(string(out))
	if err != nil || secrets.CheckHostname(hostname) != nil {
		return ""
	}
	return hostname
}
