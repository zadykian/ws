package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// ikewardUninstall is ikeward's uninstall, as the fake keys it.
const ikewardUninstall = "/usr/local/sbin/ikeward uninstall"

// withProfile has ikeward's profile installed on m, and its uninstall passing.
func withProfile(m *effecttest.Machine) {
	m.Dirs[ikeward.ConfDir] = 0o755
	m.Results[ikewardUninstall] = effecttest.Result{}
}

func TestIkewardUninstallTurnsTheVPNOffFirst(t *testing.T) {
	p, m := switchFixture("none")
	withProfile(m)
	m.Files[tunnel.YieldFile] = []byte("10.20.0.0/16\n")
	m.Files[tunnel.For("lab").State] = []byte("tier=none\nyielded=\n")
	if status, _, stderr := runWs(p, "macos", "ikeward", "uninstall"); status != 0 {
		t.Fatalf("uninstall: status = %d, stderr = %q", status, stderr)
	}
	want := []string{"root " + ikewardKeep, "root rm -f " + tunnel.YieldFile, "root " + ikewardOff, "root " + ikewardUninstall}
	if got := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !slices.Contains(want, c) }); !slices.Equal(got, want) {
		t.Errorf("uninstall's calls = %q, want %q in order", m.Calls, want)
	}
}

func TestIkewardUninstallWithNoProfileCallsNoSudo(t *testing.T) {
	p, m := switchFixture("none")
	status, stdout, stderr := runWs(p, "macos", "ikeward", "uninstall")
	if status != 0 || rooted(m.Calls) || !strings.Contains(stdout, "changes nothing") {
		t.Errorf("status = %d, stdout = %q, stderr = %q, calls = %q; want nothing done, and no sudo", status, stdout,
			stderr, m.Calls)
	}
}

func TestIkewardUninstallFailsAndNamesItselfAgain(t *testing.T) {
	p, m := switchFixture("none")
	withProfile(m)
	m.Results[ikewardUninstall] = effecttest.Result{Err: exitError(1)}
	status, _, stderr := runWs(p, "macos", "ikeward", "uninstall")
	if status != 1 || !strings.Contains(stderr, "run ws macos ikeward uninstall again") {
		t.Errorf("status = %d, stderr = %q; want 1 and uninstall named again", status, stderr)
	}
}
