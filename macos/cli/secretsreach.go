package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// reach is how ws macos secrets add gets to a host before the tunnel is up.
type reach struct {
	// name is the server that add acts on.
	name string
	// ssh is the server ssh logs in to, the host itself.
	ssh string
	// target is ssh's arguments to ssh, with the first contact's address and port where given.
	target []string
}

// reachOf returns how add reaches the server s. It refuses a server whose own file is refused, and
// a guest, whose secrets its host keeps.
func reachOf(s values.Server, address string, port int) (reach, error) {
	if err := s.FileErr(); err != nil {
		return reach{}, err
	}
	if s.Conf.Host != "" {
		return reach{}, fmt.Errorf("%s is a guest of %s, whose secrets key opens its secrets: run ws macos secrets add %s",
			s.Name, s.Conf.Host, s.Conf.Host)
	}
	return reach{name: s.Name, ssh: s.Name, target: sshTarget(s.Name, address, port)}, nil
}

// command returns ssh's arguments that run args at the host.
func (r reach) command(args ...string) []string {
	return append(append([]string(nil), r.target...), args...)
}

// secretsKeyOf reads the host's secrets key and its agent's deploy key by ssh, over the link that
// known_hosts trusts.
func secretsKeyOf(ctx context.Context, m effect.Machine, r reach) (secrets.Key, error) {
	pub, err := hostFile(ctx, m, r, agekey.SecretsKeyPub)
	if err != nil {
		return secrets.Key{}, err
	}
	deploy, err := hostFile(ctx, m, r, secrets.DeployPub)
	if err != nil {
		return secrets.Key{}, err
	}
	k, err := secrets.KeyOf(pub, deploy)
	if err != nil {
		return secrets.Key{}, fmt.Errorf("%s: %w: run ws ubuntu host setup there", r.name, err)
	}
	return k, nil
}

// hostFile reads file on the host by ssh. cat's exit 1 is a file that is not there, as ssh's own
// failure exits 255.
func hostFile(ctx context.Context, m effect.Machine, r reach, file string) ([]byte, error) {
	out, err := m.Run(ctx, "ssh", r.command("cat", file)...)
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return nil, fmt.Errorf("%s holds no %s: run ws ubuntu host setup there first, which makes it", r.name, file)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s of %s by ssh: %w", file, r.name, err)
	}
	return out, nil
}

// confirmAdd asks before an add changes the secrets, naming the label always. A secrets key that the
// label lacks is compared at its console with the line that the host's setup printed last.
// Nothing else proves it the host's own. Then each secrets key and deploy key that another label loses
// is named, with what its host loses, as a host may answer with any hostname.
func confirmAdd(ctx context.Context, c *cobra.Command, terminal bool, name string, t secrets.Taking) error {
	what := "the secrets key of " + name
	if t.New {
		q := fmt.Sprintf("The label %s of the secrets does not hold this secrets key of %s yet. %s reads\n\n"+
			"    secrets key: %s %s\n\nAt the host's console, ws ubuntu host setup prints its own as its last line.\n"+
			"Does the console print the same fingerprint?", t.Label, name, agekey.SecretsKeyPub, t.Key.Recipient,
			agekey.Fingerprint(t.Key.Recipient))
		if err := ask(ctx, c, terminal, q, what, what+" is not the console's"); err != nil {
			return err
		}
	}
	if len(t.SecretsKeys) == 0 && len(t.DeployKeys) == 0 {
		return nil
	}
	var q strings.Builder
	_, _ = fmt.Fprintf(&q, "\nUnder the label %s, the secrets key of %s opens the shared values and those of %s. "+
		"It takes from other hosts:\n\n", t.Label, name, secrets.ProfileFile(t.Label))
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
	_, _ = fmt.Fprintf(&q, "\nA rebuilt host's older secrets key and deploy key go so, and so do a renamed host's.\n"+
		"May %s lose them?", who)
	return ask(ctx, c, terminal, q.String(), what, who+" keep what they hold")
}

// ask puts question to the user, and gives an error that says nothing changed for any answer but
// yes. It asks at a terminal alone, as an answer that a pipe gives is nobody's. what names the
// subject, and no is what a no means.
func ask(ctx context.Context, c *cobra.Command, terminal bool, question, what, no string) error {
	if !terminal {
		return fmt.Errorf("no terminal to ask on about %s, so nothing changed: run add at a terminal", what)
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
