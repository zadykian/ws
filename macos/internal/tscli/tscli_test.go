package tscli_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/tscli"
)

// line is the command line of the app as the test machine keys it.
const line = "env TAILSCALE_BE_CLI=1 " + tscli.CLI + " "

func TestStatusReadsTheBackendState(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[line+"status --json"] = effecttest.Result{Out: []byte(`{"BackendState":"NeedsLogin","Self":null}`)}
	s, err := tscli.Status(t.Context(), m)
	if err != nil || s.Backend != "NeedsLogin" {
		t.Errorf("Status = %+v, %v; want NeedsLogin", s, err)
	}
}

func TestStatusFailsOnBadJSONAndOnAnExit(t *testing.T) {
	for name, r := range map[string]effecttest.Result{
		"not JSON": {Out: []byte("the extension is not allowed")},
		"exit":     {Err: errors.New("exit status 1")},
	} {
		m := effecttest.NewMachine()
		m.Results[line+"status --json"] = r
		if _, err := tscli.Status(t.Context(), m); err == nil || !strings.Contains(err.Error(), "tailscale status") {
			t.Errorf("%s: Status error = %v; want one that names tailscale status", name, err)
		}
	}
}

func TestReadPrefsReadsTheTwoSettings(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[line+"debug prefs"] = effecttest.Result{Out: []byte(`{"RouteAll":true,"CorpDNS":false,"Config":{"PrivateNodeKey":"x"}}`)}
	p, err := tscli.ReadPrefs(t.Context(), m)
	if err != nil || !p.RouteAll || p.CorpDNS {
		t.Errorf("ReadPrefs = %+v, %v; want RouteAll alone", p, err)
	}
}

func TestReadPrefsNeverNamesItsOutputInAnError(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[line+"debug prefs"] = effecttest.Result{Out: []byte("PrivateNodeKey-made-up")}
	_, err := tscli.ReadPrefs(t.Context(), m)
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("ReadPrefs error = %v; want one with none of the output", err)
	}
}

func TestSetPassesItsArgumentsAndCallsNoSudo(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[line+"set --accept-routes=true --accept-dns=false"] = effecttest.Result{}
	if err := tscli.Set(t.Context(), m, "--accept-routes=true", "--accept-dns=false"); err != nil {
		t.Fatal(err)
	}
	want := "run " + line + "set --accept-routes=true --accept-dns=false"
	if !slices.Equal(m.Calls, []string{want}) {
		t.Errorf("calls = %q; want %q alone", m.Calls, want)
	}
}
