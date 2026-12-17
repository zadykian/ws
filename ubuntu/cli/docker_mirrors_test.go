package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const dockerMirrorsFile = "[[mirror]]\nupstream = 'ghcr.io'\nserver = 'https://ghcr.io'\naddress = 'http://127.0.0.1:14402'\n"

// A guest alone pulls through the mirrors, and after Docker runs with its forward policy.
func TestDockerMirrorsAreTheGuestsAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		if has := slices.Contains(specLines(t, side, v), "state/docker-mirrors"); has != (side == "guest") {
			t.Errorf("the %s has state/docker-mirrors = %v", side, has)
		}
	}
	beforeOn(t, "guest", "state/docker-forward-policy", "state/docker-mirrors")
}

func TestDockerMirrorsCommandWritesTheFileOfEachMirror(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[values.MirrorsFile] = []byte(dockerMirrorsFile)
	m.Dirs["/etc/docker"] = 0o755
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "docker", "mirrors"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if got := string(m.Files["/etc/docker/certs.d/ghcr.io/hosts.toml"]); !strings.Contains(got, `[host."http://127.0.0.1:14402"]`) {
		t.Errorf("the file holds\n%s", got)
	}
}

// --check names what is due and writes nothing.
func TestDockerMirrorsCheckFailsWhereAFileIsDue(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[values.MirrorsFile] = []byte(dockerMirrorsFile)
	m.Dirs["/etc/docker"] = 0o755
	status, _, stderr := runWs(p, "", "ubuntu", "guest", "docker", "mirrors", "--check")
	if status != 1 || !strings.Contains(stderr, "/etc/docker/certs.d/ghcr.io/hosts.toml") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if _, ok := m.Files["/etc/docker/certs.d/ghcr.io/hosts.toml"]; ok {
		t.Error("--check wrote the file")
	}
}
