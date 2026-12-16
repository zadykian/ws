package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
)

// tailscaleMac is a Mac whose app is in the state that backend names, with its two settings.
func tailscaleMac(backend, prefs string) (*effecttest.Machine, func(int) (int, string, string)) {
	p := fakeProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[tscli.CLI], m.Modes[tscli.CLI] = nil, 0o755
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{BackendState: backend})}
	m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{Out: []byte(prefs)}
	m.Results[tsclitest.Line("set", "--accept-routes=true", "--accept-dns=true")] = effecttest.Result{}
	return m, func(euid int) (int, string, string) {
		p.Euid = euid
		return runWs(p, "macos", "tailscale", "set", "--check")
	}
}

func TestTailscaleCheckExitsByTheNodesState(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, backend, prefs string
		want                 int
	}{
		{"set", "Running", `{"RouteAll":true,"CorpDNS":true}`, 0},
		{"dns off", "Running", `{"RouteAll":true,"CorpDNS":false}`, 1},
		{"routes off", "Running", `{"RouteAll":false,"CorpDNS":true}`, 1},
		{"logged out", "NeedsLogin", `{}`, 1},
	} {
		_, run := tailscaleMac(tc.backend, tc.prefs)
		if status, _, stderr := run(501); status != tc.want {
			t.Errorf("%s: status = %d, stderr = %q; want %d", tc.name, status, stderr, tc.want)
		}
	}
}

func TestTailscaleSetSetsAndChecksNothingElse(t *testing.T) {
	t.Parallel()
	m, _ := tailscaleMac("Running", `{"RouteAll":false,"CorpDNS":false}`)
	p := fakeProcess()
	p.Machine = m
	if status, _, stderr := runWs(p, "macos", "tailscale", "set"); status != 0 {
		t.Fatalf("status = %d, stderr = %q; want 0", status, stderr)
	}
	if got := m.Calls[len(m.Calls)-1]; got != "run "+tsclitest.Line("set", "--accept-routes=true", "--accept-dns=true") {
		t.Errorf("last call = %q; want the set", got)
	}
}

func TestTailscaleRefusesRootAndRunsNothing(t *testing.T) {
	t.Parallel()
	m, run := tailscaleMac("Running", `{"RouteAll":true,"CorpDNS":true}`)
	status, _, stderr := run(0)
	if status != 1 || !strings.Contains(stderr, "not root") {
		t.Errorf("status = %d, stderr = %q; want 1 and a refusal of root", status, stderr)
	}
	if len(m.Calls) > 0 {
		t.Errorf("calls = %q; want none", m.Calls)
	}
}
