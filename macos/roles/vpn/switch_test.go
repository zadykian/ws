package vpn

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	statusLine = `scutil --nc status ws VPN`
	startLine  = `scutil --nc start ws VPN`
	stopLine   = `scutil --nc stop ws VPN`
	isOn       = "Connected\nExtended Status <dictionary> {\n  Status : 2\n}\n"
	isOff      = "Disconnected\nExtended Status <dictionary> {\n  Status : 0\n}\n"
	isStarting = "Connecting\n"
)

// switchFixture is the VPN in the state that status prints, on a clock that each sleep moves on.
func switchFixture(status string) (*effecttest.Machine, Switch, *bytes.Buffer, *clock) {
	m := effecttest.NewMachine()
	m.Results[statusLine] = Result{Out: []byte(status)}
	m.Results[startLine] = Result{}
	m.Results[stopLine] = Result{}
	var out bytes.Buffer
	k := &clock{now: time.Unix(0, 0)}
	return m, Switch{M: m, Out: &out, Sleep: k.sleep, Now: func() time.Time { return k.now }}, &out, k
}

func noRoot(t *testing.T, m *effecttest.Machine) {
	t.Helper()
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("the switch ran sudo: %q", m.Calls)
	}
}

func TestOnStartsTheServiceAndWaitsForConnected(t *testing.T) {
	t.Parallel()
	m, s, out, k := switchFixture(isOff)
	m.After = map[string]map[string]Result{startLine: {statusLine: {Out: []byte(isStarting)}}}
	reads := 0
	s.Sleep = func(ctx context.Context, d time.Duration) error {
		if reads++; reads == 2 {
			m.Results[statusLine] = Result{Out: []byte(isOn)}
		}
		return k.sleep(ctx, d)
	}
	if err := s.On(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{"run " + statusLine, "run " + startLine, "run " + statusLine, "run " + statusLine, "run " + statusLine}
	if !slices.Equal(m.Calls, want) || !strings.Contains(out.String(), `the VPN "ws VPN" is on`) {
		t.Errorf("calls %q, printed %q; want %q and the VPN on", m.Calls, out, want)
	}
	noRoot(t, m)
}

func TestOnChangesNothingWhereTheVPNIsOn(t *testing.T) {
	t.Parallel()
	m, s, out, _ := switchFixture(isOn)
	if err := s.On(t.Context()); err != nil || len(m.Calls) != 1 || !strings.Contains(out.String(), "on changes nothing") {
		t.Errorf("error %v, calls %q, printed %q; want the read alone", err, m.Calls, out)
	}
}

func TestOnStopsTheServiceWhereItDoesNotConnect(t *testing.T) {
	t.Parallel()
	m, s, _, k := switchFixture(isOff)
	m.After = map[string]map[string]Result{startLine: {statusLine: {Out: []byte(isStarting)}}}
	err := s.On(t.Context())
	if err == nil || !strings.Contains(err.Error(), `"ws VPN" is Connecting, not Connected, after 30s`) ||
		!strings.Contains(err.Error(), "on stopped the VPN again") {
		t.Errorf("error = %v, want the wait's end and the way back", err)
	}
	if k.slept != int(SwitchWait/poll) || m.Calls[len(m.Calls)-1] != "run "+stopLine {
		t.Errorf("slept %d times, calls %q; want %d and the stop last", k.slept, m.Calls, int(SwitchWait/poll))
	}
}

// stoppable is a Mac whose commands refuse to start once their context ends, as exec's do.
type stoppable struct{ *effecttest.Machine }

func (s stoppable) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.Machine.Run(ctx, name, args...)
}

func TestACtrlCInOnStopsTheService(t *testing.T) {
	t.Parallel()
	for stopErr, want := range map[error]string{nil: "on stopped the VPN again",
		errors.New("exit status 1"): "the way back failed too"} {
		m, s, _, _ := switchFixture(isOff)
		m.After = map[string]map[string]Result{startLine: {statusLine: {Out: []byte(isStarting)}}}
		m.Results[stopLine] = Result{Err: stopErr}
		ctx, stop := context.WithCancel(t.Context())
		s.M = stoppable{m}
		s.Sleep = func(ctx context.Context, _ time.Duration) error {
			stop()
			return ctx.Err()
		}
		err := s.On(ctx)
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), want) {
			t.Errorf("stop's error %v: error = %v, want the Ctrl-C and %q", stopErr, err, want)
		}
		if m.Calls[len(m.Calls)-1] != "run "+stopLine {
			t.Errorf("stop's error %v: calls %q, want the stop last", stopErr, m.Calls)
		}
	}
}

func TestOnFailsWhereScutilFindsNoService(t *testing.T) {
	t.Parallel()
	m, s, _, _ := switchFixture("")
	m.Results[statusLine] = Result{Err: errors.New("exit status 1")}
	if err := s.On(t.Context()); err == nil || len(m.Calls) != 1 {
		t.Errorf("error %v, calls %q; want the read's failure alone", err, m.Calls)
	}
}

func TestOffStopsTheServiceAndWaitsForDisconnected(t *testing.T) {
	t.Parallel()
	m, s, out, _ := switchFixture(isOn)
	m.After = map[string]map[string]Result{stopLine: {statusLine: {Out: []byte(isOff)}}}
	if err := s.Off(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"run " + statusLine, "run " + stopLine, "run " + statusLine}; !slices.Equal(m.Calls, want) ||
		!strings.Contains(out.String(), `the VPN "ws VPN" is off`) {
		t.Errorf("calls %q, printed %q; want %q and the VPN off", m.Calls, out, want)
	}
	noRoot(t, m)
}

func TestOffChangesNothingWhereTheVPNIsOff(t *testing.T) {
	t.Parallel()
	m, s, out, _ := switchFixture(isOff)
	if err := s.Off(t.Context()); err != nil || len(m.Calls) != 1 || !strings.Contains(out.String(), "off changes nothing") {
		t.Errorf("error %v, calls %q, printed %q; want the read alone", err, m.Calls, out)
	}
}

func TestOffFailsWhereTheVPNStaysOn(t *testing.T) {
	t.Parallel()
	_, s, _, _ := switchFixture(isOn)
	if err := s.Off(t.Context()); err == nil || !strings.Contains(err.Error(), "run ws macos vpn off again") {
		t.Errorf("error = %v, want the command to run again", err)
	}
}

func TestShowExitsByTheState(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]struct {
		code  int
		label string
	}{isOn: {StatusOn, "on"}, isOff: {StatusOff, "off"}, isStarting: {StatusFailing, "connecting"}} {
		_, s, out, _ := switchFixture(status)
		code, err := s.Show(t.Context())
		if err != nil || code != want.code || !strings.HasPrefix(out.String(), `the VPN "ws VPN": `+want.label+"\n") ||
			!strings.Contains(out.String(), strings.TrimSpace(status)) {
			t.Errorf("status %q: code %d, error %v, printed %q; want %d and %s", status, code, err, out, want.code, want.label)
		}
	}
}
