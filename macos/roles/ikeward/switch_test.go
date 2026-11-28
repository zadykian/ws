package ikeward_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// The lines of ikeward's commands, as the fake keys them, and the floors of lab's values.
const (
	statusLine = "/usr/local/sbin/ikeward status"
	onLine     = "/usr/local/sbin/ikeward on"
	keepLine   = "/usr/local/sbin/ikeward off --keep-floors"
	offLine    = "/usr/local/sbin/ikeward off"
	floorsText = "10.20.0.0/16 10.30.0.0/16"
)

// exit is the error of a command that exits with its status.
type exit int

func (e exit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exit) ExitCode() int { return int(e) }

// switchMachine has ikeward off, each of its commands passing, and lab's daemon loaded at tier.
func switchMachine(tier string) *effecttest.Machine {
	m := withDaemon(effecttest.NewMachine(), tier)
	m.Results[statusLine] = effecttest.Result{Err: exit(5)}
	for _, line := range []string{onLine, keepLine, offLine} {
		m.Results[line] = effecttest.Result{}
	}
	return m
}

// switcher is the switch on m, whose pauses have lab's daemon take the yield that the file holds,
// and its output in out.
func switcher(m *effecttest.Machine, out *bytes.Buffer) ikeward.Switch {
	if out == nil {
		out = &bytes.Buffer{}
	}
	return ikeward.Switch{M: m, Out: out, Sleep: func(time.Duration) {
		yield := strings.Join(strings.Fields(string(m.Files[tunnel.YieldFile])), " ")
		m.Files[tunnel.For("lab").State] = []byte(stateAt("none", yield))
	}}
}

// inOrder fails t where the calls lack one of want, or hold them in another order.
func inOrder(t *testing.T, calls []string, want ...string) {
	at := -1
	for _, w := range want {
		i := slices.Index(calls[at+1:], w)
		if i < 0 {
			t.Fatalf("%q does not come after %d in\n%q", w, at, calls)
		}
		at += i + 1
	}
}

func TestOffKeepsTheFloorsUntilTheDaemonsRouteAgain(t *testing.T) {
	m := switchMachine("none")
	m.Files[tunnel.YieldFile] = []byte(strings.ReplaceAll(floorsText, " ", "\n") + "\n")
	m.Files[tunnel.For("lab").State] = []byte(stateAt("none", floorsText))
	if err := switcher(m, nil).Off(context.Background()); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+keepLine, "root rm -f "+tunnel.YieldFile,
		"root launchctl kill SIGHUP system/"+tunnel.For("lab").Label, "root "+offLine)
	if _, ok := m.Files[tunnel.YieldFile]; ok {
		t.Error("off kept the yield")
	}
}

// Off runs its three steps from whatever state on left: nothing, the yield alone, or the yield
// with a daemon that took it.
func TestOffEndsCleanFromAnyStateBetween(t *testing.T) {
	for name, set := range map[string]func(m *effecttest.Machine){
		"nothing":   func(*effecttest.Machine) {},
		"the yield": func(m *effecttest.Machine) { m.Files[tunnel.YieldFile] = []byte("10.20.0.0/16\n") },
		"the yield taken": func(m *effecttest.Machine) {
			m.Files[tunnel.YieldFile] = []byte("10.20.0.0/16\n")
			m.Files[tunnel.For("lab").State] = []byte(stateAt("none", "10.20.0.0/16"))
		},
	} {
		m := switchMachine("none")
		set(m)
		if err := switcher(m, nil).Off(context.Background()); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		inOrder(t, m.Calls, "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine)
	}
}

func TestOffStopsAtAFailedStepAndNamesOffAgain(t *testing.T) {
	m := switchMachine("none")
	m.Results[keepLine] = effecttest.Result{Err: exit(1)}
	err := switcher(m, nil).Off(context.Background())
	if err == nil || !strings.Contains(err.Error(), "run ws macos ikeward off again") {
		t.Errorf("err = %v, want one that names off again", err)
	}
	if want := []string{"root " + keepLine}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q alone: the floors and the yield stay", m.Calls, want)
	}

	m = switchMachine("none")
	m.Files[tunnel.For("lab").State] = []byte(stateAt("none", "10.20.0.0/16"))
	err = ikeward.Switch{M: m, Sleep: func(time.Duration) {}}.Off(context.Background())
	if err == nil || !strings.Contains(err.Error(), "run ws macos ikeward off again") {
		t.Errorf("err = %v, want one that names off again", err)
	}
	if slices.Contains(m.Calls, "root "+offLine) {
		t.Errorf("ran ikeward off before the daemons took the floors back: calls = %q", m.Calls)
	}
}
