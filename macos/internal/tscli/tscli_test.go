package tscli_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
)

func TestStatusReadsTheBackendState(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: []byte(`{"BackendState":"NeedsLogin","Self":null}`)}
	s, err := tscli.Status(t.Context(), m)
	if err != nil || s.BackendState != "NeedsLogin" {
		t.Errorf("Status = %+v, %v; want NeedsLogin", s, err)
	}
}

func TestStatusFailsOnAnExitWithNoJSON(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		r    effecttest.Result
		want string
	}{
		"not JSON": {effecttest.Result{Out: []byte("the extension is not allowed")}, "tailscale status --json gave no JSON"},
		"exit":     {effecttest.Result{Out: []byte("the extension is not allowed"), Err: errors.New("exit status 1")}, "tailscale status: exit status 1"},
	} {
		m := effecttest.NewMachine()
		m.Results[tsclitest.Line("status", "--json")] = c.r
		if _, err := tscli.Status(t.Context(), m); err == nil || err.Error() != c.want {
			t.Errorf("%s: Status error = %v; want %q, with none of the output", name, err, c.want)
		}
	}
}

func TestReadPrefsReadsTheTwoSettings(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{Out: []byte(`{"RouteAll":true,"CorpDNS":false,"Config":{"PrivateNodeKey":"x"}}`)}
	p, err := tscli.ReadPrefs(t.Context(), m)
	if err != nil || !p.RouteAll || p.CorpDNS {
		t.Errorf("ReadPrefs = %+v, %v; want RouteAll alone", p, err)
	}
}

func TestStatusTakesTheJSONOfAnExit(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{BackendState: "NeedsLogin"}), Err: errors.New("exit status 1")}
	if s, err := tscli.Status(t.Context(), m); err != nil || s.BackendState != "NeedsLogin" {
		t.Errorf("Status = %+v, %v; want NeedsLogin", s, err)
	}
}

func TestReadPrefsFailsWhereASettingIsMissing(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{Out: []byte(`{"CorpDNS":false}`)}
	if _, err := tscli.ReadPrefs(t.Context(), m); err == nil {
		t.Error("prefs without RouteAll read as settled")
	}
}

func TestReadPrefsNeverNamesItsOutputInAnError(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("debug", "prefs")] = effecttest.Result{Out: []byte("PrivateNodeKey-made-up")}
	_, err := tscli.ReadPrefs(t.Context(), m)
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("ReadPrefs error = %v; want one with none of the output", err)
	}
}

func TestSetPassesItsArgumentsAndCallsNoSudo(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("set", "--accept-routes=true", "--accept-dns=false")] = effecttest.Result{}
	if err := tscli.Set(t.Context(), m, "--accept-routes=true", "--accept-dns=false"); err != nil {
		t.Fatal(err)
	}
	want := "run " + tsclitest.Line("set", "--accept-routes=true", "--accept-dns=false")
	if !slices.Equal(m.Calls, []string{want}) {
		t.Errorf("calls = %q; want %q alone", m.Calls, want)
	}
}

// silent is a Mac whose app gives the command line no answer: a run ends with its context alone.
type silent struct {
	effect.Machine
	left time.Duration
}

func (m *silent) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	if until, ok := ctx.Deadline(); ok {
		m.left = time.Until(until)
	}
	<-ctx.Done()
	return nil, errors.New("signal: killed")
}

// An app that was never opened holds the command line with no end, and with it a whole setup.
func TestARunWithNoAnswerEndsAtItsDeadline(t *testing.T) {
	t.Parallel()
	past, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	m := &silent{Machine: effecttest.NewMachine()}
	_, err := tscli.Status(past, m)
	if err == nil || !strings.Contains(err.Error(), "tailscale status: no answer") {
		t.Errorf("Status error = %v; want one that says the app gave no answer", err)
	}
}

// The caller's own end is no silence of the app, and the error must not send the user to it.
func TestARunCarriesADeadlineOfSeconds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	m := &silent{Machine: effecttest.NewMachine()}
	done := make(chan error, 1)
	go func() {
		_, err := tscli.ReadPrefs(ctx, m)
		done <- err
	}()
	cancel()
	if err := <-done; err == nil || strings.Contains(err.Error(), "no answer") {
		t.Errorf("ReadPrefs error = %v; want the run's own, as its caller ended it", err)
	}
	if m.left <= 0 || m.left > 10*time.Second {
		t.Errorf("the run had %s left; want a deadline of seconds", m.left)
	}
}
