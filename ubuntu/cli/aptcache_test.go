package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
)

func TestAptCacheMirrorsPrintsOneURLALine(t *testing.T) {
	p := fakeProcess()
	p.Machine.(*effecttest.Machine).Files[aptcache.SourcesFile] = []byte("URIs: http://mirror.example/ubuntu\n")
	status, stdout, stderr := runWs(p, "", "ubuntu", "host", "apt-cache", "mirrors")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if status != 0 || stderr != "" || len(lines) < 2 || lines[0] != "http://mirror.example/ubuntu/" {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}
