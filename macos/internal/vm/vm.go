// Package vm tells whether the Mac is a virtual machine, which has no Secure Enclave and no
// system extension of Tailscale's app allowed.
package vm

import (
	"context"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Present reports whether the hypervisor bit is set, as sysctl kern.hv_vmm_present prints 1. A
// sysctl that fails or prints anything else reads as a real Mac.
func Present(ctx context.Context, m effect.Machine) bool {
	out, err := m.Run(ctx, "sysctl", "-n", "kern.hv_vmm_present")
	return err == nil && strings.TrimSpace(string(out)) == "1"
}
