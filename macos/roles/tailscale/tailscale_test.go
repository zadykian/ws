package tailscale_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
	"github.com/zadykian/ws/macos/roles/tailscale"
)

// appOf is a Mac with the app, in the state that backend names, with the two settings.
func appOf(backend string, routeAll, corpDNS bool) (tailscale.App, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Files[tscli.CLI], m.Modes[tscli.CLI] = nil, 0o755
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{BackendState: backend})}
	prefs := map[bool]string{true: "true", false: "false"}
	m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{
		Out: []byte(`{"RouteAll":` + prefs[routeAll] + `,"CorpDNS":` + prefs[corpDNS] + `}`)}
	m.Results[tsclitest.Line("set", "--accept-routes=true", "--accept-dns=true")] = effecttest.Result{}
	return tailscale.App{M: m}, m
}

func TestPlanIsEmptyWhereTheNodeRunsAndTakesTheTailnetsDNS(t *testing.T) {
	t.Parallel()
	a, m := appOf("Running", true, true)
	if cs, err := a.Plan(t.Context()); err != nil || len(cs) != 0 {
		t.Errorf("Plan = %v, %v; want none", cs, err)
	}
	for _, call := range m.Calls {
		if strings.Contains(call, " set ") || strings.HasPrefix(call, "root ") {
			t.Errorf("a plan called %q; want it to read alone", call)
		}
	}
}

func TestPlanSetsWhereARouteOrDNSIsWrong(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ routeAll, corpDNS bool }{
		"routes off": {false, true}, "dns off": {true, false}, "both": {false, false},
	} {
		a, _ := appOf("Running", tc.routeAll, tc.corpDNS)
		cs, err := a.Plan(t.Context())
		if err != nil || len(cs) != 1 || !strings.HasSuffix(cs[0].String(), "--accept-dns") {
			t.Errorf("%s: Plan = %v, %v; want the one change", name, cs, err)
		}
	}
}

func TestApplySetsBothSettingsOnceAndNothingElse(t *testing.T) {
	t.Parallel()
	a, m := appOf("Running", false, false)
	cs, err := a.Plan(t.Context())
	if err != nil || len(cs) != 1 {
		t.Fatalf("Plan = %v, %v", cs, err)
	}
	m.Calls = nil
	if err := cs[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{"run " + tsclitest.Line("set", "--accept-routes=true", "--accept-dns=true")}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("Apply called %q; want %q", m.Calls, want)
	}
}

func TestPlanFailsWhereTheNodeIsNotRunning(t *testing.T) {
	t.Parallel()
	for _, backend := range []string{"NeedsLogin", "Stopped", "NoState", "NeedsMachineAuth", "Starting"} {
		a, m := appOf(backend, true, true)
		_, err := a.Plan(t.Context())
		if err == nil || !strings.Contains(err.Error(), backend) || !strings.Contains(err.Error(), "runbook") {
			t.Errorf("%s: Plan error = %v; want one that names the state and the runbook", backend, err)
		}
		if slices.Contains(m.Calls, "run "+tsclitest.Line("debug", "prefs")) {
			t.Errorf("%s: Plan read the settings of a node that is not running", backend)
		}
	}
}

func TestPlanFailsWhereTheCommandLineFails(t *testing.T) {
	t.Parallel()
	a, m := appOf("Running", true, true)
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := a.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "runbook") {
		t.Errorf("Plan error = %v; want one that names the runbook", err)
	}
}

// A client that omits a pref would plan a set at every run: the plan fails, as the host's does.
func TestPlanFailsWhereAPrefIsMissing(t *testing.T) {
	t.Parallel()
	for name, prefs := range map[string]string{"RouteAll": `{"CorpDNS":true}`, "CorpDNS": `{"RouteAll":true}`} {
		a, m := appOf("Running", true, true)
		m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{Out: []byte(prefs)}
		if cs, err := a.Plan(t.Context()); err == nil || len(cs) != 0 {
			t.Errorf("%s missing: Plan = %v, %v; want a failure and no change", name, cs, err)
		}
	}
}

// A logged-out app may exit non-zero and say its state in JSON, which the plan names.
func TestPlanNamesTheStateOfAnAppThatExitsWithJSON(t *testing.T) {
	t.Parallel()
	a, m := appOf("Running", true, true)
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{BackendState: "NeedsLogin"}), Err: errors.New("exit status 1")}
	if _, err := a.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "NeedsLogin") {
		t.Errorf("Plan error = %v; want one that names NeedsLogin", err)
	}
}

func TestPlanFailsWhereTheAppIsMissing(t *testing.T) {
	t.Parallel()
	a, m := appOf("Running", true, true)
	delete(m.Files, tscli.CLI)
	delete(m.Modes, tscli.CLI)
	_, err := a.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "ws macos setup") {
		t.Errorf("Plan error = %v; want one that names setup", err)
	}
	if len(m.Calls) > 1 {
		t.Errorf("calls = %q; want no command run where the file is missing", m.Calls)
	}
}
