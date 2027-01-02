package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// firstBootLog is where cloud-init keeps the first boot's output.
	firstBootLog = "/var/log/cloud-init-output.log"
	// bootSteps is the script that cloud-init makes of a cloud VM's runcmd: the firewall and ws's fetch.
	bootSteps = "/var/lib/cloud/instance/scripts/runcmd"
	// hostClone is the host's clone of the secrets, which the setup under them makes.
	hostClone = "/var/lib/ws/secrets"
	// firstBootLine waits for cloud-init, whose own exit stops nothing, and exits 127 where the boot
	// left no ws. e2e/metal/boot_test.go holds the same text.
	firstBootLine = `! command -v cloud-init >/dev/null || cloud-init status --wait >/dev/null
[ -x /usr/local/bin/ws ] || exit 127`
)

// firstBoot waits for the server's first boot to end, whose last step on a cloud VM fetches ws, and
// fails where that boot left none.
func firstBoot(c *cobra.Command, m effect.Machine, r reach) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "waiting for the first boot of %s to end\n", r.name)
	_, err := m.Run(c.Context(), "ssh", r.command(firstBootLine)...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return nil
	case c.Context().Err() != nil:
		return fmt.Errorf("enroll stopped waiting for the first boot of %s, which goes on there: enroll again once it ends",
			r.name)
	case errors.As(err, &exit) && exit.ExitCode() == 127:
		return fmt.Errorf("the first boot of %s left no ws there: read %s, mend what it names, run sh %s, which takes "+
			"the boot's steps again, and enroll again", r.name, firstBootLog, bootSteps)
	}
	// No card signed the login, the host is not up yet, or root there lacks the card's key. The console
	// reaches a host of the last.
	return fmt.Errorf("cannot log in to %s: %w: plug a card in, enroll again once it answers, "+
		"else read %s, and root's authorized_keys for the card's key, at its console",
		r.name, err, firstBootLog)
}

// firstSetup runs the first setup of a host that holds no clone of the secrets yet, and so makes its
// deploy key. The host's own runs keep any other host's setup.
func firstSetup(c *cobra.Command, m effect.Machine, r reach) error {
	_, err := m.Run(c.Context(), "ssh", r.command("test", "-e", hostClone)...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return follow(c, m, r, firstRun)
	}
	return fmt.Errorf("cannot tell by ssh whether %s holds %s: %w: enroll again once the host answers", r.name, hostClone, err)
}
