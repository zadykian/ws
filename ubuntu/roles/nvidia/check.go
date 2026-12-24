// Package nvidia reads whether the host's NVIDIA driver works, for the doctor's check gpu. See
// ubuntu/roles/nvidia/README.md.
package nvidia

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
)

const (
	// module and driverPackage are those of the unit state/nvidia-reboot (units.toml.tmpl).
	module        = "nvidia"
	driverPackage = "nvidia-utils-595-server"
	// smiBound ends a wait on nvidia-smi, which answers in a few seconds where the driver works. The
	// check's timeout in mise.host.toml stands above it.
	smiBound = 20 * time.Second
)

// driverWhen is the when of packages/nvidia, the host's driver.
var driverWhen = map[string]string{"side": "host", "container": "!yes", "gpu_vendor": "0x10de"}

// Off returns why the host takes no driver, or "" where it takes one.
func Off(ctx context.Context, m effect.Machine) (string, error) {
	return kind.Off(ctx, m, "host", driverWhen)
}

// Check returns a line that says why the driver does not work, or "" where nvidia-smi exits 0. A
// driver that waits for its reboot is the one cause it gives, as nvidia-smi fails until then.
func Check(ctx context.Context, m effect.Machine) (string, error) {
	if due, err := kind.RebootDue(ctx, m, module, driverPackage); err != nil || due != "" {
		// A module that a reboot did not load is absent as one before its first reboot is.
		if _, gone := m.Stat("/sys/module/" + module + "/version"); err == nil && errors.Is(gone, fs.ErrNotExist) {
			due += " Where a reboot came since the install, modprobe nvidia and journalctl -k say why it did not load."
		}
		return due, err
	}
	bounded, cancel := context.WithTimeout(ctx, smiBound)
	defer cancel()
	type answer struct {
		out []byte
		err error
	}
	answered := make(chan answer, 1)
	// A wedged driver holds nvidia-smi in the kernel, where no signal ends it, so the wait ends
	// without it.
	go func() {
		out, err := m.Run(bounded, "nvidia-smi")
		answered <- answer{out, err}
	}()
	var a answer
	select {
	case a = <-answered:
	case <-bounded.Done():
		a.err = bounded.Err()
	}
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case bounded.Err() != nil && a.err != nil:
		return fmt.Sprintf("nvidia-smi did not end in %s, as where the driver hangs: journalctl -k holds the driver's error, "+
			"and a reboot ends the hang", smiBound), nil
	case a.err != nil:
		// nvidia-smi prints its reason on standard output.
		return strings.Join(strings.Fields(fmt.Sprintf("nvidia-smi fails: %v %s", a.err, a.out)), " "), nil
	}
	return "", nil
}
