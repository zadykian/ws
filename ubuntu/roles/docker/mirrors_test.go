package docker

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// twoMirrors is the file that the host pushes: Docker Hub and ghcr.io, at the first two ports.
const twoMirrors = "[[mirror]]\nupstream = 'docker.io'\nserver = 'https://registry-1.docker.io'\naddress = 'http://127.0.0.1:14401'\n\n" +
	"[[mirror]]\nupstream = 'ghcr.io'\nserver = 'https://ghcr.io'\naddress = 'http://127.0.0.1:14402'\n"

// settle plans each resource, as a procedure does, applies its changes, and gives their headlines.
func settle(t *testing.T, rs []resource.Resource) []string {
	t.Helper()
	var heads []string
	for _, r := range rs {
		changes, err := r.Plan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range changes {
			heads = append(heads, step.Headline(c))
			if err := c.Apply(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	return heads
}

func machineWithMirrors(text string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[values.MirrorsFile] = []byte(text)
	m.Dirs["/etc/docker"] = 0o755
	return m
}

// Each mirror is the first host of its upstream's file, with the upstream's own server as the
// fallback after it, and the mirror takes no push.
func TestDockerMirrorsWritesHostsTOML(t *testing.T) {
	m := machineWithMirrors(twoMirrors)
	rs, err := Mirrors(m)
	if err != nil {
		t.Fatal(err)
	}
	settle(t, rs)
	got := string(m.Files["/etc/docker/certs.d/ghcr.io/hosts.toml"])
	if !file.Ours([]byte(got)) {
		t.Errorf("the file is not marked as ws's:\n%s", got)
	}
	for _, want := range []string{"server = \"https://ghcr.io\"\n", "[host.\"http://127.0.0.1:14402\"]\n", "capabilities = [\"pull\", \"resolve\"]\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the file lacks %q:\n%s", want, got)
		}
	}
	if hub := string(m.Files["/etc/docker/certs.d/docker.io/hosts.toml"]); !strings.Contains(hub, "server = \"https://registry-1.docker.io\"\n") ||
		!strings.Contains(hub, "http://127.0.0.1:14401") {
		t.Errorf("Docker Hub's file:\n%s", hub)
	}
	if strings.Contains(got, "push") {
		t.Errorf("the mirror takes a push:\n%s", got)
	}
	rs, err = Mirrors(m)
	if err != nil {
		t.Fatal(err)
	}
	if heads := settle(t, rs); len(heads) != 0 {
		t.Errorf("a second run plans %q, want nothing", heads)
	}
}

// A mirror that the file lacks has its own hosts.toml removed, and no other.
func TestDockerMirrorsRemovesItsOwnGoneFile(t *testing.T) {
	m := machineWithMirrors(twoMirrors)
	m.Dirs[CertsDir] = 0o755
	own := file.Header("#") + "\nserver = \"https://quay.io\"\n"
	m.Files[CertsDir+"/quay.io/hosts.toml"] = []byte(own)
	m.Dirs[CertsDir+"/quay.io"] = 0o755
	rs, err := Mirrors(m)
	if err != nil {
		t.Fatal(err)
	}
	if heads := settle(t, rs); !slices.Contains(heads, "remove "+CertsDir+"/quay.io/hosts.toml") {
		t.Errorf("changes %q lack the removal", heads)
	}
	if _, ok := m.Files[CertsDir+"/quay.io/hosts.toml"]; ok {
		t.Error("the gone mirror's file stays")
	}
}

// A hosts.toml that ws did not write is the maintainer's, whatever its upstream's name.
func TestDockerMirrorsLeavesAnotherFile(t *testing.T) {
	m := machineWithMirrors(twoMirrors)
	m.Dirs[CertsDir] = 0o755
	m.Dirs[CertsDir+"/quay.io"] = 0o755
	m.Files[CertsDir+"/quay.io/hosts.toml"] = []byte("server = \"https://quay.io\"\n")
	rs, err := Mirrors(m)
	if err != nil {
		t.Fatal(err)
	}
	settle(t, rs)
	if _, ok := m.Files[CertsDir+"/quay.io/hosts.toml"]; !ok {
		t.Error("another's file went")
	}
}

// Every guest has a host that pushes the file, so a missing one means the push never ran.
func TestDockerMirrorsFailsWithoutTheFile(t *testing.T) {
	_, err := Mirrors(effecttest.NewMachine())
	if err == nil || !strings.Contains(err.Error(), values.MirrorsFile) {
		t.Errorf("err = %v, want one that names %s", err, values.MirrorsFile)
	}
}
