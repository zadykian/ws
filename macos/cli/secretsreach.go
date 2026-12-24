package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// reach is how ws macos secrets add and servers enroll get to a host, whose ssh config the Mac may
// lack yet.
type reach struct {
	// name is the server that the command acts on.
	name string
	// ssh is the name that ssh logs in to the host itself by, host.NAME, and the alias of its key.
	ssh string
	// target is ssh's arguments to ssh, with the first contact's address and port where given.
	target []string
}

// reachOf returns how a command reaches the server s. It refuses a server whose own file is refused.
func reachOf(s values.Server, address string, port int) (reach, error) {
	if err := s.FileErr(); err != nil {
		return reach{}, err
	}
	host := sshcfg.HostOf(s.Name)
	return reach{name: s.Name, ssh: host, target: sshTarget(host, address, port)}, nil
}

// command returns ssh's arguments that run args at the host.
func (r reach) command(args ...string) []string {
	return append(append([]string(nil), r.target...), args...)
}

// secretsKeyOf reads the host's secrets key by ssh, over the link that known_hosts trusts.
func secretsKeyOf(ctx context.Context, m effect.Machine, r reach) (secrets.Key, error) {
	pub, err := hostFile(ctx, m, r, agekey.SecretsKeyPub)
	if err != nil {
		return secrets.Key{}, err
	}
	recipient, err := secrets.RecipientOf(pub)
	if err != nil {
		return secrets.Key{}, fmt.Errorf("%s: %w: run ws ubuntu host setup there", r.name, err)
	}
	return secrets.Key{Recipient: recipient}, nil
}

// deployKeyOf reads the host agent's deploy key by ssh, as secretsKeyOf does.
func deployKeyOf(ctx context.Context, m effect.Machine, r reach) (string, error) {
	text, err := hostFile(ctx, m, r, secrets.DeployPub)
	if err != nil {
		return "", err
	}
	key, err := secrets.DeployKeyOf(text)
	if err != nil {
		return "", fmt.Errorf("%s: %w: run ws ubuntu host setup there", r.name, err)
	}
	return key, nil
}

// hostFile reads file on the host by ssh. cat's exit 1 is a file that is not there, as ssh's own
// failure exits 255.
func hostFile(ctx context.Context, m effect.Machine, r reach, file string) ([]byte, error) {
	out, err := m.Run(ctx, "ssh", r.command("cat", file)...)
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, fmt.Errorf("%s holds no %s: run ws ubuntu host setup there first", r.name, file)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s of %s by ssh: %w: run the command again once the host answers", file, r.name, err)
	}
	return out, nil
}

// confirmAdd asks before an add changes the secrets, or Deploy the deploy keys, naming the label
// always. A secrets key that the label lacks is compared at its console with the line that the
// host's setup printed last. Nothing else proves it the host's own. Then each secrets key and
// deploy key that another label loses is named, with what its host loses, as a host may answer
// with any hostname.
func confirmAdd(ctx context.Context, c *cobra.Command, terminal bool, name string, t secrets.Taking) error {
	what := "the secrets key of " + name
	if t.Key.Recipient == "" {
		what = "the deploy key of " + name
	}
	if t.New {
		q := fmt.Sprintf("The label %s of the secrets lacks this secrets key of %s:\n\n"+
			"    secrets key: %s %s\n\nAt the host's console, ws ubuntu host setup prints its own as its last line.\n"+
			"yes adds the key, and any other answer changes nothing.\n"+
			"Does the console print the same fingerprint?", t.Label, name, t.Key.Recipient,
			agekey.Fingerprint(t.Key.Recipient))
		if err := ask(ctx, c, terminal, q, what, what+" is not the console's"); err != nil {
			return err
		}
	}
	if len(t.SecretsKeys) == 0 && len(t.DeployKeys) == 0 {
		return nil
	}
	var q strings.Builder
	if len(t.SecretsKeys) > 0 {
		_, _ = fmt.Fprintf(&q, "\nUnder the label %s, the secrets key of %s opens the values of %s. "+
			"It takes from other hosts:\n\n", t.Label, name, secrets.ProfileFile(t.Label))
	} else {
		_, _ = fmt.Fprintf(&q, "\nThe deploy key of %s, titled %s, takes from other hosts:\n\n", name, t.Label)
	}
	var losers []string
	for _, l := range t.SecretsKeys {
		_, _ = fmt.Fprintf(&q, "    - the secrets key %s leaves the label %s in %s, whose new values its host opens no more\n",
			agekey.Fingerprint(l.Recipient), l.Label, values.List(l.Files))
		losers = append(losers, l.Label)
	}
	for _, d := range t.DeployKeys {
		if d.Key == t.Key.DeployKey {
			_, _ = fmt.Fprintf(&q, "    - the deploy key %s goes, as it holds this host's key, which comes back "+
				"titled %s\n", d.Title, t.Label)
		} else {
			_, _ = fmt.Fprintf(&q, "    - the deploy key %s, of another key, goes, and its host fetches the secrets no "+
				"more\n", d.Title)
		}
		losers = append(losers, d.Title)
	}
	slices.Sort(losers)
	who := values.List(slices.Compact(losers))
	_, _ = fmt.Fprintf(&q, "\nA rebuilt or renamed host's older keys go so.\n"+
		"yes takes them, and any other answer changes nothing.\nMay %s lose them?", who)
	return ask(ctx, c, terminal, q.String(), what, who+" keep what they hold")
}

// ask puts question to the user, and gives an error that says nothing changed for any answer but
// yes. It asks at a terminal alone, as an answer that a pipe gives is nobody's. what names the
// subject, and no is what a no means.
func ask(ctx context.Context, c *cobra.Command, terminal bool, question, what, no string) error {
	if !terminal {
		return fmt.Errorf("no terminal to ask on about %s, so nothing changed: run it at a terminal", what)
	}
	_, _ = fmt.Fprint(c.ErrOrStderr(), question+" (yes/no) [no]: ")
	answer, err := readLine(ctx, c.InOrStdin())
	if err != nil {
		return fmt.Errorf("no answer on %s, so nothing changed: %w", what, err)
	}
	if answer != "yes" {
		return fmt.Errorf("%s, so nothing changed", no)
	}
	return nil
}
