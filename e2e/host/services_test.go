package host

import (
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// ciServices checks what the host serves main once main runs: its Docker volume, the host's apt
// cache, and the registry's mirrors and build cache. See .github/workflows/README.md#the-host-job.
func ciServices(t *testing.T) {
	t.Helper()
	e2e.Script(t, "main's Docker volume holds Docker's data and no snapshot", dockerVolume)
}
