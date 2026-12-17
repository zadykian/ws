package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
)

func TestAptCacheMirrorsPrintsOneURLALine(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	p.Machine.(*effecttest.Machine).Files[aptcache.SourcesFile] = []byte("URIs: http://mirror.example/ubuntu\n")
	status, stdout, stderr := runWs(p, "", "ubuntu", "host", "apt-cache", "mirrors")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if status != 0 || stderr != "" || len(lines) < 2 || lines[0] != "http://mirror.example/ubuntu/" {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}

func TestAptCacheAuthRefusesANonRoot(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	p.Euid = 1000
	status, _, stderr := runWs(p, "", "ubuntu", "host", "apt-cache", "auth", "--check")
	if want := "ws ubuntu host apt-cache auth: run it as root\n"; status != 1 || stderr != want {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

func TestAptCacheAuthCheckFailsWhereThePasswordIsDue(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Results["getent group "+aptcache.Group] = effecttest.Result{Out: []byte(aptcache.Group + ":x:108:\n")}
	status, _, stderr := runWs(p, "", "ubuntu", "host", "apt-cache", "auth", "--check")
	if want := "ws ubuntu host apt-cache auth: changes are due\n"; status != 1 || !strings.HasSuffix(stderr, want) {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if _, ok := m.Files[aptcache.AuthFile]; ok {
		t.Error("--check wrote the file")
	}
}
