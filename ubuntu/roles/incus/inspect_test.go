package incus

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	listFailed = "systemctl list-units --state=failed --no-legend --plain"
	miserc     = `grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml`
)

var (
	inspected  = values.Guest{Name: "lab"}
	labRunning = []Instance{{Name: "lab", Status: "Running"}}
)

// cleanGuest is a machine whose guest lab passes each read.
func cleanGuest() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[key(inLab("true"))] = effecttest.Result{}
	m.Results[key(inLab(listFailed))] = effecttest.Result{}
	m.Results[key(inLab(heldScript, hostOnly...))] = effecttest.Result{}
	for _, p := range absent {
		m.Results[key(inLab(p.script))] = effecttest.Result{Err: effecttest.ExitError(1)}
	}
	m.Results[key(inLab(miserc))] = effecttest.Result{}
	return m
}

func TestInspectPassesACleanGuest(t *testing.T) {
	t.Parallel()
	if problems := Inspect(t.Context(), cleanGuest(), labRunning, inspected); len(problems) != 0 {
		t.Errorf("Inspect = %q; want none", problems)
	}
}

// Each read fails alone, and names the guest and what it found.
func TestInspectNamesEachFind(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		set  func(m *effecttest.Machine)
		want string
	}{
		"failed units": {func(m *effecttest.Machine) {
			m.Results[key(inLab(listFailed))] = effecttest.Result{Out: []byte("a.service loaded failed failed A\nb.timer loaded failed failed B\n")}
		}, "the guest lab has failed units: a.service, b.timer"},
		"a host's file": {func(m *effecttest.Machine) {
			m.Results[key(inLab(heldScript, hostOnly...))] = effecttest.Result{Out: []byte("/var/lib/ws/secrets\n")}
		}, "the guest lab holds /var/lib/ws/secrets"},
		"miserc": {func(m *effecttest.Machine) {
			m.Results[key(inLab(miserc))] = effecttest.Result{Err: effecttest.ExitError(1)}
		}, "the guest lab holds a miserc whose env is not guest alone"},
	}
	for _, p := range absent {
		cases[p.script] = struct {
			set  func(m *effecttest.Machine)
			want string
		}{func(m *effecttest.Machine) { m.Results[key(inLab(p.script))] = effecttest.Result{} }, "the guest lab " + p.problem}
	}
	for name, c := range cases {
		m := cleanGuest()
		c.set(m)
		if got := Inspect(t.Context(), m, labRunning, inspected); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: Inspect = %q; want %q", name, got, c.want)
		}
	}
}

// A read that meets its limit after it found a host's file reports both.
func TestInspectReportsAFindBeforeTheLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := cleanGuest()
		m.Streamers = map[string]effecttest.Streamer{key(inLab(heldScript, hostOnly...)): func(ctx context.Context, spec effect.StreamSpec) (int, error) {
			_, _ = io.WriteString(spec.Stdout, "/var/lib/ws/secrets\n")
			<-ctx.Done()
			return -1, ctx.Err()
		}}
		got := Inspect(t.Context(), m, labRunning, inspected)
		if len(got) != 2 || !strings.Contains(got[0], "did not end in 10s") || got[1] != "the guest lab holds /var/lib/ws/secrets" {
			t.Errorf("Inspect = %q; want the limit, then the file", got)
		}
	})
}

// A line of the guest's own that names no file of the list goes unprinted.
func TestInspectPrintsNoLineOfTheGuests(t *testing.T) {
	t.Parallel()
	m := cleanGuest()
	m.Results[key(inLab(heldScript, hostOnly...))] = effecttest.Result{Out: []byte("made-up-secret\n")}
	if got := Inspect(t.Context(), m, labRunning, inspected); len(got) != 0 {
		t.Errorf("Inspect = %q; want none", got)
	}
}

func TestInspectStopsAtAGuestThatDoesNotRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		held []Instance
		want string
	}{
		"stopped": {[]Instance{{Name: "lab", Status: "Stopped"}}, "the guest lab is Stopped, not Running"},
		"missing": {[]Instance{{Name: "other", Status: "Running"}}, "the guest lab is missing"},
	} {
		m := effecttest.NewMachine()
		if got := Inspect(t.Context(), m, c.held, inspected); !slices.Equal(got, []string{c.want}) || len(m.Calls) != 0 {
			t.Errorf("%s: Inspect = %q, calls %q; want %q and no call", name, got, m.Calls, c.want)
		}
	}
}

// A guest that runs no command fails, and no later read runs, as each would pass where incus fails.
func TestInspectStopsAtAGuestThatRunsNoCommand(t *testing.T) {
	t.Parallel()
	m := cleanGuest()
	m.Results[key(inLab("true"))] = effecttest.Result{Err: effecttest.ExitError(1)}
	got := Inspect(t.Context(), m, labRunning, inspected)
	if len(got) != 1 || !strings.HasPrefix(got[0], "the guest lab runs no command") || len(m.Calls) != 1 {
		t.Errorf("Inspect = %q, calls %q; want one problem after one call", got, m.Calls)
	}
}

// A read that ends with no exit status, or by a signal, as one cut off, fails rather than passes.
func TestInspectFailsAReadWithNoAnswer(t *testing.T) {
	t.Parallel()
	for _, cut := range []error{errors.New("signal: killed"), effecttest.ExitError(137)} {
		m := cleanGuest()
		m.Results[key(inLab(absent[0].script))] = effecttest.Result{Err: cut}
		got := Inspect(t.Context(), m, labRunning, inspected)
		if len(got) != 1 || !strings.HasPrefix(got[0], "the guest lab did not answer") {
			t.Errorf("%v: Inspect = %q; want the read that did not answer", cut, got)
		}
	}
}
