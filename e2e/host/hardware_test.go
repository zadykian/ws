package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// wifiOff is what ws's read of the wifi role's last unit says on a machine with no wireless link.
const wifiOff = `state/wifi-power-save: off on this machine, as its wireless is not "yes"`

// hardware checks the roles of the hardware that the runner lacks, on the first setup's output.
// The runner's board is no fans' board, so the fans' units are off by their fact: no service, no
// config and no driver.
func hardware(t *testing.T, log string) {
	t.Helper()
	e2e.Check(t, "no ws-fans service", missing("/etc/systemd/system/ws-fans.service"))
	e2e.Check(t, "no fans config", missing("/etc/ws/fans.json"))
	e2e.Check(t, "no fans driver", noFansDriver)
	e2e.Check(t, "the runner has no TPM, so the lockout guard is off", func(ctx context.Context) error {
		if err := missing("/dev/tpmrm0")(ctx); err != nil {
			return err
		}
		if !strings.Contains(log, "guard/sshagent-lockout: off on this machine") {
			return errors.New("the first setup printed no line that guard/sshagent-lockout is off on this machine")
		}
		return nil
	})
	// mise writes no unit that reads in sync, as an off one does, so the setup's output holds no line
	// of the role's. A read of its last unit gives the reason.
	e2e.Check(t, "the runner has no wireless link, so the wifi role is off", wifiRoleOff)
}

// noFansDriver holds where DKMS lists no nct6687. A runner with no dkms lists none either, as the
// shell's pipe into grep took it.
func noFansDriver(ctx context.Context) error {
	r := e2e.Run(ctx, "dkms", "status")
	if err := r.Exits(0); errors.Is(err, e2e.ErrBound) {
		return err
	}
	if strings.Contains(r.Stdout, "nct6687") {
		return fmt.Errorf("dkms status lists nct6687: %q", r.Text())
	}
	return nil
}

// wifiRoleOff holds where ws's read of state/wifi-power-save, in the host's tree, says why the unit
// is off: no wireless link. It may say so on stdout or stderr.
func wifiRoleOff(ctx context.Context) error {
	r := e2e.Cmd{Args: []string{ws, "unit", "read", "state/wifi-power-save"}, Dir: "/opt/ws/ubuntu/host",
		Show: io.Discard}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, wifiOff) {
		return fmt.Errorf("ws unit read state/wifi-power-save printed %q, want a line with %q", r.Text(), wifiOff)
	}
	return nil
}
