package tailscale

import (
	"context"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/internal/vm"
)

// lookupWait bounds one lookup, as a resolver that the tailnet sends to may not answer.
const lookupWait = 3 * time.Second

// Lookup returns the first IPv4 address that the Mac's resolver gives NAME.internal, which the
// tailnet's split DNS sends to the host called name, or "none". It asks dscacheutil, which goes
// through the system's resolver and its split entries, as dig would not. A VM reads no tailnet,
// so it shows "-" there.
func Lookup(ctx context.Context, m effect.Machine, name string) string {
	if vm.Present(ctx, m) {
		return "-"
	}
	ctx, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	out, err := m.Run(ctx, "dscacheutil", "-q", "host", "-a", "name", name+".internal")
	if err != nil {
		return "none"
	}
	for line := range strings.Lines(string(out)) {
		if addr, ok := strings.CutPrefix(strings.TrimSpace(line), "ip_address:"); ok && strings.TrimSpace(addr) != "" {
			return strings.TrimSpace(addr)
		}
	}
	return "none"
}
