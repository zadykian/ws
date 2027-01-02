package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
)

// hostRun is a run of the host's setup in a unit of systemd's, so that a dropped link leaves it going.
type hostRun struct {
	// unit is the run's unit, and create the shell that makes it where the host has none.
	unit, create string
	// name and takes are the run's name and its usual length on a new host, and then is what enroll
	// does after it.
	name, takes, then string
}

// firstRun sets a new host up. No ssh of enroll's counts as work there, and Go needs a HOME. It waits
// for Ubuntu's own upgrade and suspends needrestart, as either could restart the unit amid a step.
var firstRun = hostRun{
	unit: "ws-first-setup.service",
	// RemainAfterExit keeps a run that passed from a second start, until a reboot drops the unit.
	create: `[ -n "$(systemctl show -P FragmentPath "$u")" ] ||
    systemd-run -q --no-block --unit="$u" -p Type=oneshot -p RemainAfterExit=yes \
        -p After=apt-daily-upgrade.service -E HOME=/root -E NEEDRESTART_SUSPEND=1 \
        /usr/local/bin/ws ubuntu host setup --cut-work
`,
	name: "the first setup", takes: "8 to 14 minutes", then: "sends the fleet key",
}

// fetchRun runs the host's setup under the secrets, by a unit that the first one made.
var fetchRun = hostRun{
	unit: "ws-secrets-fetch.service",
	name: "the setup under the secrets", takes: "20 to 40 minutes", then: "adds the guests' signing keys",
}

// line starts the run or joins one that goes on, shows its journal until it ends, and exits with its
// result. It asks for the unit's job each second, as an upgrade of systemd or libc6 re-executes systemd,
// which cuts off a systemctl that waits. e2e/metal/boot_test.go holds the first run's text.
func (h hostRun) line() string {
	return `u=` + h.unit + `; t=$(date +%s)
` + h.create + `journalctl -f -o cat -u "$u" --since "@$t" & j=$!
systemctl start --no-block "$u"; s=$?
until w=$(systemctl show -P Job "$u" 2>/dev/null) && [ -z "$w" ]; do sleep 1; done
[ "$(systemctl show -P Result "$u")" = success ] || s=1
sleep 2; kill "$j"; exit "$s"`
}

// follow runs h on the host, and shows its journal until it ends. ssh exits 255 where it lost the
// host, or never reached it, so the run may go on there.
func follow(c *cobra.Command, m effect.Machine, r reach, h hostRun) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "running %s on %s, which takes %s on a new host\n", h.name, r.name, h.takes)
	err := m.PassInput(c.Context(), nil, "ssh", r.command(h.line())...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return nil
	case c.Context().Err() != nil:
		return fmt.Errorf("%s still runs on %s: journalctl -fu %s there follows it, and another enroll joins it, then %s",
			h.name, r.name, h.unit, h.then)
	case errors.As(err, &exit) && exit.ExitCode() == 255:
		return fmt.Errorf("ssh lost %s, where %s may go on: journalctl -fu %s there follows it, and another enroll "+
			"joins it, then %s", r.name, h.name, h.unit, h.then)
	}
	return fmt.Errorf("%s on %s failed: %w: read journalctl -u %s there, mend what it names and enroll again, which then %s",
		h.name, r.name, err, h.unit, h.then)
}
