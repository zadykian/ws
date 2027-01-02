package cli

import (
	"path/filepath"
	"slices"
	"testing"
)

// hostRoles are the roles that hold a mise.host.toml: the host runs these.
var hostRoles = []string{"aptcache", "base", "caddy", "disks", "docker", "doctor", "fans", "fork", "fresh", "gitproxy", "ikeward", "incus", "notify", "nvidia", "otelcol", "registry", "secrets", "security", "shell", "signoz", "sshagent", "tailscale", "wifi"}

func TestTheHostRunsItsRoles(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(rolesDir + "/*/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, filepath.Base(filepath.Dir(f)))
	}
	if !slices.Equal(got, hostRoles) {
		t.Errorf("the roles with a mise.host.toml are %v, want %v", got, hostRoles)
	}
}
