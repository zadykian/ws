package incus

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	listFailed = "systemctl list-units --state=failed --no-legend --plain"
	miserc     = `grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml`
)

var (
	probed     = values.Guest{Name: "lab"}
	labRunning = []Instance{{Name: "lab", Status: "Running"}}
)

// cleanGuest is a machine whose guest lab passes each probe.
func cleanGuest() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[key(inGuest("lab", "true"))] = effecttest.Result{}
	m.Results[key(inGuest("lab", listFailed))] = effecttest.Result{}
	m.Results[key(inGuest("lab", heldScript, hostOnly...))] = effecttest.Result{}
	for _, p := range absent {
		m.Results[key(inGuest("lab", p.script))] = effecttest.Result{Err: effecttest.ExitError(1)}
	}
	m.Results[key(inGuest("lab", miserc))] = effecttest.Result{}
	return m
}

func TestProbePassesACleanGuest(t *testing.T) {
	if problems := Probe(t.Context(), cleanGuest(), labRunning, probed); len(problems) != 0 {
		t.Errorf("Probe = %q; want none", problems)
	}
}

// Each probe fails alone, and names the guest and what it found.
func TestProbeNamesEachFind(t *testing.T) {
	cases := map[string]struct {
		set  func(m *effecttest.Machine)
		want string
	}{
		"failed units": {func(m *effecttest.Machine) {
			m.Results[key(inGuest("lab", listFailed))] = effecttest.Result{Out: []byte("a.service loaded failed failed A\nb.timer loaded failed failed B\n")}
		}, "the guest lab has failed units: a.service, b.timer"},
		"a host's file": {func(m *effecttest.Machine) {
			m.Results[key(inGuest("lab", heldScript, hostOnly...))] = effecttest.Result{Out: []byte("/etc/ws/gh-token\n")}
		}, "the guest lab holds /etc/ws/gh-token"},
		"miserc": {func(m *effecttest.Machine) {
			m.Results[key(inGuest("lab", miserc))] = effecttest.Result{Err: effecttest.ExitError(1)}
		}, "the guest lab holds a miserc whose env is not guest alone"},
	}
	for _, p := range absent {
		cases[p.script] = struct {
			set  func(m *effecttest.Machine)
			want string
		}{func(m *effecttest.Machine) { m.Results[key(inGuest("lab", p.script))] = effecttest.Result{} }, "the guest lab " + p.problem}
	}
	for name, c := range cases {
		m := cleanGuest()
		c.set(m)
		if got := Probe(t.Context(), m, labRunning, probed); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: Probe = %q; want %q", name, got, c.want)
		}
	}
}

// A line of the guest's own that names no file of the list goes unprinted.
func TestProbePrintsNoLineOfTheGuests(t *testing.T) {
	m := cleanGuest()
	m.Results[key(inGuest("lab", heldScript, hostOnly...))] = effecttest.Result{Out: []byte("made-up-secret\n")}
	if got := Probe(t.Context(), m, labRunning, probed); len(got) != 0 {
		t.Errorf("Probe = %q; want none", got)
	}
}

func TestProbeStopsAtAGuestThatDoesNotRun(t *testing.T) {
	for name, c := range map[string]struct {
		held []Instance
		want string
	}{
		"stopped": {[]Instance{{Name: "lab", Status: "Stopped"}}, "the guest lab is Stopped, not Running"},
		"missing": {[]Instance{{Name: "other", Status: "Running"}}, "the guest lab is missing"},
	} {
		m := effecttest.NewMachine()
		if got := Probe(t.Context(), m, c.held, probed); !slices.Equal(got, []string{c.want}) || len(m.Calls) != 0 {
			t.Errorf("%s: Probe = %q, calls %q; want %q and no call", name, got, m.Calls, c.want)
		}
	}
}

// A guest that runs no command fails, and no later probe runs, as each would pass where incus fails.
func TestProbeStopsAtAGuestThatRunsNoCommand(t *testing.T) {
	m := cleanGuest()
	m.Results[key(inGuest("lab", "true"))] = effecttest.Result{Err: effecttest.ExitError(1)}
	got := Probe(t.Context(), m, labRunning, probed)
	if len(got) != 1 || !strings.HasPrefix(got[0], "the guest lab runs no command") || len(m.Calls) != 1 {
		t.Errorf("Probe = %q, calls %q; want one problem after one call", got, m.Calls)
	}
}

// A probe that ends with no exit status, as one cut off, fails rather than passes.
func TestProbeFailsAProbeWithNoAnswer(t *testing.T) {
	m := cleanGuest()
	m.Results[key(inGuest("lab", absent[0].script))] = effecttest.Result{Err: errors.New("signal: killed")}
	got := Probe(t.Context(), m, labRunning, probed)
	if len(got) != 1 || !strings.HasPrefix(got[0], "the guest lab did not answer") {
		t.Errorf("Probe = %q; want the probe that did not answer", got)
	}
}
