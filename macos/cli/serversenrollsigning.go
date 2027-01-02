package cli

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// guestKeys holds a directory per guest on the host, with its signing key's sign.pub.
const guestKeys = "/var/lib/ws/keys/guests"

// addSigningKeys adds each guest's signing key that the maintainer's account lacks, so that its
// commits show verified, and returns every guest's key by its name. A guest with no sign.pub yet waits
// for the next enroll. A read that fails ends it, as a key left out looks old to dropOldSigningKeys.
func addSigningKeys(c *cobra.Command, m effect.Machine, r reach) (map[string]string, error) {
	ctx := c.Context()
	out, err := m.Run(ctx, "ssh", r.command("test ! -d "+guestKeys+" || find "+guestKeys+" -mindepth 2 -maxdepth 2 -name sign.pub")...)
	if err != nil {
		return nil, fmt.Errorf("cannot list the guests' keys of %s by ssh: %w", r.name, err)
	}
	guests := map[string]string{}
	for _, pub := range strings.Fields(string(out)) {
		guest := path.Base(path.Dir(pub))
		if !secrets.GuestName.MatchString(guest) {
			continue
		}
		key, err := m.Run(ctx, "ssh", r.command("cat", pub)...)
		if err != nil {
			return nil, fmt.Errorf("cannot read the signing key of %s on %s by ssh: %w", guest, r.name, err)
		}
		guests[guest] = string(key)
	}
	added, err := secrets.AddSigningKeys(ctx, m, r.name, guests)
	for _, title := range added {
		_, _ = fmt.Fprintf(c.OutOrStdout(), "added the signing key %s\n", title)
	}
	return guests, err
}

// dropOldSigningKeys deletes the keys titled GUEST@NAME at GitHub that guests lacks, once the user
// says yes. Else it returns the lines to delete them by hand. A Ctrl-C at the bootstrap's sudo ends
// the command's context, under which gh would list no key to name.
func dropOldSigningKeys(c *cobra.Command, p enginecli.Env, name string, guests map[string]string) ([]string, error) {
	byHand, err := secrets.DropSigningKeys(context.WithoutCancel(c.Context()), p.Machine, c.OutOrStdout(), name, guests,
		func(old []string) error { return confirmOldKeys(c, p.Console.IsTerminal(), name, old) })
	if err != nil {
		return nil, fmt.Errorf("%w: enroll again, which asks anew", err)
	}
	if len(byHand) > 0 {
		byHand = append([]string{pushFirst + " before you delete a key below."}, byHand...)
	}
	return byHand, nil
}

// pushFirst is what the delete of a signing key costs, and the way around it.
const pushFirst = "GitHub verifies a commit at its push. One that an old key signed and that is not pushed yet would count " +
	"as unverified, and a ruleset may refuse it: push the commits of each guest and its forks"

// confirmOldKeys asks before the signing keys old of the server name's guests go.
func confirmOldKeys(c *cobra.Command, terminal bool, name string, old []string) error {
	if c.Context().Err() != nil {
		return fmt.Errorf("enroll was stopped, so GitHub keeps the old signing keys of %s", name)
	}
	q := fmt.Sprintf("\nGitHub holds signing keys of %s that no guest there holds now:\n\n    - %s\n\n%s first.\n"+
		"yes deletes the keys, and any other answer keeps them.\nDelete them?", name, strings.Join(old, "\n    - "), pushFirst)
	what := "the old signing keys of " + name
	return ask(c.Context(), c, terminal, q, what, what+" got no yes", "GitHub keeps them")
}
