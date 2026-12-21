package incus

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ReadyScript waits for the boot to end, then for cloud-init, which gives a guest or a fork its
// name and host keys, and a guest its netplan. Its status is cloud-init's.
const ReadyScript = `systemctl is-system-running --wait >/dev/null 2>&1; cloud-init status --wait >/dev/null`

// Ready reports whether ReadyScript's exit status says that the boot and cloud-init are over.
// Status 2, cloud-init's recoverable error, is over too. The fork service reads a fork's by it.
func Ready(status int) bool { return status == 0 || status == 2 }

// Runs reports whether Incus lists the instance as running. One not listed does not run.
func (e Exec) Runs(ctx context.Context) (bool, error) {
	var all []Instance
	err := e.within(ctx, List, func(ctx context.Context) (err error) {
		all, err = Instances(ctx, e.M)
		return err
	})
	return slices.ContainsFunc(all, func(i Instance) bool { return i.Name == e.Name && i.Status == "Running" }), err
}

// WaitReady returns once the instance's boot and cloud-init are over, as Ready reads them. A first
// boot is not, so the plan of a guest's setup waits for it, as a plan before it would read a guest
// with no network.
func (e Exec) WaitReady(ctx context.Context) error {
	_, err := e.Script(ctx, Boot, ReadyScript)
	var exit *Exit
	switch {
	case !errors.As(err, &exit):
		return err
	case Ready(exit.Code):
		return nil
	}
	return fmt.Errorf("the boot or cloud-init failed: %w", err)
}
