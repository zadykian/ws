package incus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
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
		want fault.Fault
	}{
		"a failed unit": {func(m *effecttest.Machine) {
			m.Results[key(inLab(listFailed))] = effecttest.Result{Out: []byte("a.service loaded failed failed A\n")}
		}, fault.Fault{Subject: "lab: a.service failed", Text: "the guest lab has a failed unit: a.service"}},
		"a host's file": {func(m *effecttest.Machine) {
			m.Results[key(inLab(heldScript, hostOnly...))] = effecttest.Result{Out: []byte("/var/lib/ws/secrets\n")}
		}, fault.Fault{Subject: "lab: holds the host's files", Text: "the guest lab holds /var/lib/ws/secrets"}},
		"miserc": {func(m *effecttest.Machine) {
			m.Results[key(inLab(miserc))] = effecttest.Result{Err: effecttest.ExitError(1)}
		}, fault.Fault{Subject: "lab: wrong mise env", Text: "the guest lab holds a miserc whose env is not guest alone"}},
	}
	for _, p := range absent {
		cases[p.script] = struct {
			set  func(m *effecttest.Machine)
			want fault.Fault
		}{func(m *effecttest.Machine) { m.Results[key(inLab(p.script))] = effecttest.Result{} }, fault.Fault{Subject: "lab: " + p.subject, Text: "the guest lab " + p.problem}}
	}
	for name, c := range cases {
		m := cleanGuest()
		c.set(m)
		if got := Inspect(t.Context(), m, labRunning, inspected); !slices.Equal(got, []fault.Fault{c.want}) {
			t.Errorf("%s: Inspect = %q; want %q", name, got, c.want)
		}
	}
}

// A word that systemd allows no unit gives the one subject, as the bot's message would show a link.
// Its own text stays in the line that the check prints.
func TestInspectNamesNoOtherWordInASubject(t *testing.T) {
	t.Parallel()
	m := cleanGuest()
	units := []string{`dev-disk-by\x2duuid-1.swap`, "user@1000.service", "https://a.example/login", "run-https://a.example/x.service", "a.example", "é.service"}
	m.Results[key(inLab(listFailed))] = effecttest.Result{Out: []byte(strings.Join(units, " loaded failed failed A\n"))}
	got := Inspect(t.Context(), m, labRunning, inspected)
	want := []fault.Fault{
		{Subject: `lab: dev-disk-by\x2duuid-1.swap failed`, Text: `the guest lab has a failed unit: dev-disk-by\x2duuid-1.swap`},
		{Subject: "lab: misnamed unit failed", Text: "the guest lab has a failed unit: https://a.example/login, run-https://a.example/x.service, a.example, é.service"},
		{Subject: "lab: user@1000.service failed", Text: "the guest lab has a failed unit: user@1000.service"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %q, want %q", got, want)
	}
}

// The units of systemd-run share one subject, as each run names one anew. The guest's own words
// bound neither the count of subjects nor the length of a name, so ws does.
func TestInspectBoundsTheFailedUnits(t *testing.T) {
	t.Parallel()
	m := cleanGuest()
	list := "run-r1.service loaded failed failed A\nrun-r2.scope loaded failed failed B\n" + strings.Repeat("a", 400) + ".service loaded failed failed C\n"
	for i := range 60 {
		list = fmt.Sprintf("s%02d.service loaded failed failed S\n", i) + list
	}
	m.Results[key(inLab(listFailed))] = effecttest.Result{Out: []byte(list)}
	got := Inspect(t.Context(), m, labRunning, inspected)
	if len(got) != maxFailed+1 {
		t.Fatalf("Inspect gives %d faults, want %d and a line of the rest", len(got), maxFailed)
	}
	for i, want := range map[int]fault.Fault{
		0:  {Subject: "lab: misnamed unit failed", Text: "the guest lab has a failed unit: " + strings.Repeat("a", 255)},
		1:  {Subject: "lab: run-* failed", Text: "the guest lab has a failed unit: run-r1.service, run-r2.scope"},
		49: {Subject: "lab: s47.service failed", Text: "the guest lab has a failed unit: s47.service"},
		50: {Text: "the guest lab lists more failed units, 62 in all"},
	} {
		if got[i] != want {
			t.Errorf("fault %d is %q, want %q", i, got[i], want)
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
		if len(got) != 2 || !strings.Contains(got[0].Text, "did not end in 10s") || got[1].Text != "the guest lab holds /var/lib/ws/secrets" {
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
		want fault.Fault
	}{
		"stopped": {[]Instance{{Name: "lab", Status: "Stopped"}}, fault.Fault{Subject: "lab: down", Text: "the guest lab is Stopped, not Running"}},
		"missing": {[]Instance{{Name: "other", Status: "Running"}}, fault.Fault{Subject: "lab: missing", Text: "the guest lab is missing"}},
	} {
		m := effecttest.NewMachine()
		if got := Inspect(t.Context(), m, c.held, inspected); !slices.Equal(got, []fault.Fault{c.want}) || len(m.Calls) != 0 {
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
	if len(got) != 1 || got[0].Subject != "lab: no answer" || !strings.HasPrefix(got[0].Text, "the guest lab runs no command") || len(m.Calls) != 1 {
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
		if len(got) != 1 || got[0].Subject != "lab: no answer" || !strings.HasPrefix(got[0].Text, "the guest lab did not answer") {
			t.Errorf("%v: Inspect = %q; want the read that did not answer", cut, got)
		}
	}
}
