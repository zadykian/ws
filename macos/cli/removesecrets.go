package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"filippo.io/age"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// skipByHand is the way out of a removal that the secrets stop.
const skipByHand = "run remove --skip-secrets and do by hand what it prints, a new fleet key included"

// dropSecrets gives the fleet a new key that each server of stays is sent. Then name's deploy key
// and its guests' signing keys go. It asks name's host nothing, as a dead one's keys go too. byHand is
// what it leaves to the user, also beside an error past an open pull request.
func dropSecrets(c *cobra.Command, p enginecli.Env, name string, skip bool, stays values.Fleet) (byHand []string, err error) {
	ctx, m := c.Context(), p.Machine
	home := p.Getenv("HOME")
	if home == "" {
		return nil, errors.New("HOME is not set")
	}
	keys := fmt.Sprintf("delete the deploy key titled %s from the secrets' repository, and each signing key titled GUEST@%s at https://github.com/settings/keys. Then give "+
		"the fleet a new key, which %s keeps: see %s", name, name, name, secrets.NewFleetPage)
	if skip {
		return []string{fmt.Sprintf("By hand: remove skipped the secrets: %s", keys)}, nil
	}
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return nil, err
	}
	if _, err := m.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return []string{fmt.Sprintf("By hand: this Mac has no fnox key, %s: from a Mac that has one, %s", keyFile, keys)}, nil
	} else if err != nil {
		return nil, fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	unreached, err := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile}.Remove(ctx,
		secrets.Removal{Server: name, Stays: stays.Names(), Send: sendFleet(m, stays),
			Age: macAge(c.ErrOrStderr())})
	var enroll []string
	for _, s := range unreached {
		enroll = append(enroll, fmt.Sprintf("By hand: %s took no new fleet key, and opens no shared value once it "+
			"lands: run ws macos servers enroll %s", s, s))
	}
	if err != nil {
		return enroll, fmt.Errorf("%w: mend it, or %s", err, skipByHand)
	}
	signingByHand, err := secrets.DropSigningKeys(ctx, m, c.OutOrStdout(), name, nil, nil)
	if err != nil {
		return enroll, fmt.Errorf("%w: mend it, or %s", err, skipByHand)
	}
	return slices.Concat(signingByHand, enroll), nil
}

// sendFleet sends a server of fleet the fleet's identities as enroll does, but asks nothing: ssh
// reaches a host that known_hosts holds alone.
func sendFleet(m effect.Machine, fleet values.Fleet) secrets.Send {
	return func(ctx context.Context, server string, ids []*age.X25519Identity) error {
		s, _ := fleet.Server(server)
		r, err := reachOf(s)
		if err != nil {
			return err
		}
		r.target = append([]string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o",
			"ConnectTimeout=10"}, r.target...)
		return sealFleet(ctx, m, r, ids...)
	}
}
