package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// A guest's device of a mirror follows the port that the mirror's unit holds. The file of the last
// run says it, and the mirror's place in the list does not. A new mirror takes no dropped one's
// port. The build cache's device comes first.
func TestRegistryHandlesFollowTheLastRunsPorts(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	three := values.Registry{Mirrors: []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}}
	m.Files[values.MirrorsFile] = []byte("[[mirror]]\nupstream = 'docker.io'\naddress = 'http://127.0.0.1:14401'\n" +
		"[[mirror]]\nupstream = 'ghcr.io'\naddress = 'http://127.0.0.1:14402'\n[[mirror]]\nupstream = 'mcr.microsoft.com'\naddress = 'http://127.0.0.1:14403'\n")
	hs, err := registryHandles(m, values.Registry{Mirrors: []string{"mcr.microsoft.com", "quay.io"}})
	if err != nil || len(hs) != 3 || hs[0].Device != "registry-cache" || hs[1].Device != "registry-mirror-3" || hs[2].Device != "registry-mirror-4" {
		t.Errorf("handles = %+v, %v; want registry-cache, registry-mirror-3 and registry-mirror-4", hs, err)
	}
	if hs, err = registryHandles(effecttest.NewMachine(), three); err != nil || len(hs) != 4 || hs[3].Device != "registry-mirror-3" {
		t.Errorf("a first run: handles = %+v, %v", hs, err)
	}
}
