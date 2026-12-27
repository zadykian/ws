package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
)

// firstBootLog is where cloud-init keeps the first boot's output.
const firstBootLog = "/var/log/cloud-init-output.log"

// mendBoot ends each error of a first boot that did not pass, or whose end cannot be read.
const mendBoot = "read " + firstBootLog + " there, then run ws ubuntu host setup, reboot it and enroll again"

// firstBootLine waits while cloud-init runs, then prints the boot it last ran in and its record.
// `cloud-init status --wait` ends early on a host of Ubuntu's installer, whose cloud-init disables
// itself before it runs ws's setup. e2e/metal/boot_test.go holds the same text.
const firstBootLine = `command -v cloud-init >/dev/null || exit 127
run=/run/cloud-init record=/var/lib/cloud/data/status.json
while [ -e "$run/status.json" ] && [ ! -e "$run/result.json" ]; do
    case $(systemctl show -P ActiveState cloud-init-main.service) in inactive | failed) break ;; esac
    sleep 1
done
if [ -e "$run/status.json" ]; then echo this; else echo earlier; fi
if [ -e "$record" ]; then cat "$record"; fi`

// bootStage is a stage of cloud-init's in its record. Finished is nil where the stage never ended.
type bootStage struct {
	Finished *float64            `json:"finished"`
	Errors   []string            `json:"errors"`
	Warned   map[string][]string `json:"recoverable_errors"`
}

// firstBoot waits for the server's first boot to end, as cloud-init runs it, and fails where it
// failed. A boot that ended with warnings goes on, and so does a host with no cloud-init, exit 127.
func firstBoot(c *cobra.Command, m effect.Machine, r reach) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "waiting for the first boot of %s to end\n", r.name)
	out, err := m.Run(c.Context(), "ssh", r.command(firstBootLine)...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return judgeBoot(c, r, string(out))
	case c.Context().Err() != nil:
		return fmt.Errorf("enroll stopped waiting for the first boot of %s, which goes on there: enroll again once it ends",
			r.name)
	case !errors.As(err, &exit) || exit.ExitCode() == 255:
		// No card signed the login, the host is not up yet, or root there lacks the card's key. The
		// console reaches a host of the last.
		return fmt.Errorf("cannot log in to %s: %w: plug a card in, enroll again once it answers, "+
			"else read %s, and root's authorized_keys for the card's key, at its console",
			r.name, err, firstBootLog)
	case exit.ExitCode() == 127:
		return nil
	}
	return fmt.Errorf("cannot read how the first boot of %s ended: %w: %s", r.name, err, mendBoot)
}

// judgeBoot reads what firstBootLine printed. A failure stops enroll until the next boot, as a host
// mended by hand reboots. The installer's host keeps the failed record even then, or one cut short
// that does not parse, so enroll says so and goes on.
func judgeBoot(c *cobra.Command, r reach, out string) error {
	boot, text, _ := strings.Cut(out, "\n")
	if boot == "earlier" && text == "" {
		return nil // cloud-init is there, and never ran
	}
	var record struct {
		V1 struct {
			Local   bootStage `json:"init-local"`
			Network bootStage `json:"init"`
			Config  bootStage `json:"modules-config"`
			Final   bootStage `json:"modules-final"`
		} `json:"v1"`
	}
	err := json.Unmarshal([]byte(text), &record)
	if err != nil && boot != "earlier" {
		return fmt.Errorf("cannot read cloud-init's record of the first boot of %s: %w: %s", r.name, err, mendBoot)
	}
	v := record.V1
	failed, warned := err != nil || v.Final.Finished == nil, false
	for _, stage := range []bootStage{v.Local, v.Network, v.Config, v.Final} {
		failed = failed || len(stage.Errors) > 0
		warned = warned || len(stage.Warned) > 0
	}
	switch {
	case failed && boot == "earlier":
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "the first boot of %s failed, or a reboot cut it: where enroll fails too, "+
			"run ws ubuntu host setup there, which must exit 0, and enroll again\n", r.name)
	case failed:
		return fmt.Errorf("the first boot of %s failed: %s", r.name, mendBoot)
	case warned:
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "the first boot of %s ended with warnings: read %s there\n", r.name, firstBootLog)
	}
	return nil
}
