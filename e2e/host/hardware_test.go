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

// nvidiaPackages are the names that packages.tmpl of the role nvidia gives over the kernel flavors.
// A machine with the card installs the modules of its own flavors alone.
var nvidiaPackages = []string{
	"nvidia-headless-no-dkms-595-server-open",
	"nvidia-utils-595-server",
	"linux-modules-nvidia-595-server-open-generic",
	"linux-modules-nvidia-595-server-open-generic-7.0",
	"linux-modules-nvidia-595-server-open-generic-hwe-26.04",
	"linux-modules-nvidia-595-server-open-generic-hwe-26.04-edge",
}

// hardware checks the roles of the hardware that the runner lacks.
// The runner's board is no fans' board, so the fans' units are off by their fact: no service, no
// config and no driver.
func hardware(t *testing.T) {
	t.Helper()
	e2e.Check(t, "no ws-fans service", missing("/etc/systemd/system/ws-fans.service"))
	e2e.Check(t, "no fans config", missing("/etc/ws/fans.json"))
	e2e.Check(t, "no fans driver", noFansDriver)
	// A read of the role's last unit gives the reason.
	e2e.Check(t, "the runner has no wireless link, so the wifi role is off", wifiRoleOff)
	// The runner has no NVIDIA card, so no setup of the job's asks apt for the driver.
	e2e.Check(t, "apt finds each of NVIDIA's packages", nvidiaInArchive)
}

// nvidiaInArchive holds where a simulated install, over the lists that the setup left, takes each
// package by its own name. The exit alone proves less: apt-get takes an unknown name that holds a
// dot for a regular expression. So the package with -edge could stand in for the one without it.
func nvidiaInArchive(ctx context.Context) error {
	r := e2e.Run(ctx, append([]string{"apt-get", "install", "-s"}, nvidiaPackages...)...)
	if err := r.Exits(0); err != nil {
		return err
	}
	var gone []string
	for _, name := range nvidiaPackages {
		if !strings.Contains("\n"+r.Stdout, "\nInst "+name+" ") {
			gone = append(gone, name)
		}
	}
	if len(gone) > 0 {
		return fmt.Errorf("apt-get install -s exited 0 and installs no %s: %q", strings.Join(gone, ", "), r.Text())
	}
	return nil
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
