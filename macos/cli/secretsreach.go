package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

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
	// ssh is the server ssh logs in to: the server itself, or the guest's host.
	ssh string
	// target is ssh's arguments to ssh, with the first contact's address and port where given.
	target []string
	// host is the guest's host, and empty for a host. add sets none, as it refuses a guest; a
	// guest's commands run through its host by incus exec.
	host string
}

// reachOf returns how add reaches the server s. It refuses a server whose own file is refused, and
// a guest, whose secrets its host keeps.
func reachOf(s values.Server, address string, port int) (reach, error) {
	if err := s.FileErr(); err != nil {
		return reach{}, err
	}
	if s.Conf.Host != "" {
		return reach{}, fmt.Errorf("%s is a guest of %s, whose keeper holds its secrets: run ws macos secrets add %s",
			s.Name, s.Conf.Host, s.Conf.Host)
	}
	return reach{name: s.Name, ssh: s.Name, target: sshTarget(s.Name, address, port)}, nil
}

// command returns ssh's arguments that run args at the server: in the guest by incus exec, where
// the server is one.
func (r reach) command(args ...string) []string {
	if r.host == "" {
		return append(append([]string(nil), r.target...), args...)
	}
	return append(append(append([]string(nil), r.target...), "incus", "exec", r.name, "--"), args...)
}

// keeperOf reads the host's keeper and its agent's deploy key by ssh, over the link that
// known_hosts trusts.
func keeperOf(ctx context.Context, m effect.Machine, r reach) (secrets.Keeper, error) {
	pub, err := hostFile(ctx, m, r, agekey.KeeperPub)
	if err != nil {
		return secrets.Keeper{}, err
	}
	deploy, err := hostFile(ctx, m, r, secrets.DeployPub)
	if err != nil {
		return secrets.Keeper{}, err
	}
	k, err := secrets.KeeperOf(pub, deploy)
	if err != nil {
		return secrets.Keeper{}, fmt.Errorf("%s: %w: run ws ubuntu host setup there", r.name, err)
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

// confirmKeeper asks the user to compare the keeper's line with the one that the host's setup
// printed last at its console. Nothing else proves that the recipient is the host's own.
func confirmKeeper(ctx context.Context, c *cobra.Command, name, recipient string) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "The secrets do not hold this keeper of %s yet. %s reads\n\n    keeper: %s %s\n\n"+
		"At the host's console, ws ubuntu host setup prints its own as its last line.\n"+
		"Does the console print the same fingerprint? (yes/no) [no]: ", name, agekey.KeeperPub, recipient,
		agekey.Fingerprint(recipient))
	answer, err := readLine(ctx, c.InOrStdin())
	if err != nil {
		return fmt.Errorf("no answer on the keeper of %s, so nothing changed: %w", name, err)
	}
	if answer != "yes" {
		return fmt.Errorf("the keeper of %s is not the console's, so nothing changed", name)
	}
	return nil
}
