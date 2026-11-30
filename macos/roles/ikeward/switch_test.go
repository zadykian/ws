package ikeward_test

import (
	"bytes"
	"context"
	"errors"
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

var floors = strings.Fields(floorsText)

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

// signalled is a machine whose commands end with their context, as exec's do, and whose context
// ends as the command at cancelAt starts, as a Ctrl-C does.
type signalled struct {
	*effecttest.Machine
	cancelAt string
	cancel   context.CancelFunc
}

func (s signalled) Pass(ctx context.Context, root bool, name string, args ...string) error {
	if strings.Join(append([]string{name}, args...), " ") == s.cancelAt {
		s.cancel()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Machine.Pass(ctx, root, name, args...)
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

// taken fails t where a call of calls holds part.
func taken(t *testing.T, calls []string, part string) {
	if slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, part) }) {
		t.Errorf("a call holds %q:\n%q", part, calls)
	}
}

func TestOnReadsTheGuardYieldsThenRunsIkewardOn(t *testing.T) {
	m := switchMachine("none")
	if err := switcher(m, nil).On(context.Background(), "lab", floors, false); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+statusLine, "read "+tunnel.For("lab").State, "write root "+tunnel.YieldFile+" 644",
		"root launchctl kill SIGHUP system/"+tunnel.For("lab").Label, "root "+onLine)
	if got := string(m.Files[tunnel.YieldFile]); got != "10.20.0.0/16\n10.30.0.0/16\n" {
		t.Errorf("the yield = %q, want the floors", got)
	}
	taken(t, m.Calls, "ikeward off")
}

func TestOnWhileOnChangesNothingAndSkipsTheGuard(t *testing.T) {
	m := switchMachine("lan")
	m.Results[statusLine] = effecttest.Result{Out: []byte("ok\n")}
	var out bytes.Buffer
	if err := switcher(m, &out).On(context.Background(), "lab", floors, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"root " + statusLine}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q alone", m.Calls, want)
	}
	if !strings.Contains(out.String(), "on already") {
		t.Errorf("out = %q, want it to say the VPN is on already", out.String())
	}
}

// A status other than 0 and 5 reads as failing, with its status: the VPN may be on with a check
// that fails. With a profile, off then on mends it; with none, install does.
func TestOnFailsWhereIkewardsStatusFails(t *testing.T) {
	for _, code := range []int{1, 2, 3} {
		for profile, want := range map[bool]string{true: "run ws macos ikeward off, then on",
			false: "run ws macos ikeward install"} {
			m := switchMachine("none")
			if profile {
				m.Dirs[ikeward.ConfDir] = 0o755
			}
			m.Results[statusLine] = effecttest.Result{Out: []byte("charon: dead\n"), Err: exit(code)}
			var out bytes.Buffer
			err := switcher(m, &out).On(context.Background(), "lab", floors, false)
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("exit status %d", code)) ||
				!strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "neither") {
				t.Errorf("status %d, profile %t: err = %v, want the status and %q", code, profile, err, want)
			}
			if out.String() != "charon: dead\n" {
				t.Errorf("out = %q, want ikeward's status", out.String())
			}
			if want := []string{"root " + statusLine, "stat " + ikeward.ConfDir}; !slices.Equal(m.Calls, want) {
				t.Errorf("calls = %q, want %q alone: the status, then what to mend", m.Calls, want)
			}
			taken(t, m.Calls, tunnel.YieldFile)
			taken(t, m.Calls, "/usr/local/sbin/ikeward o")
		}
	}
}

func TestOnRefusesWhileTheKeysServerMayAnswer(t *testing.T) {
	m := switchMachine("lan")
	err := switcher(m, nil).On(context.Background(), "lab", floors, false)
	if err == nil || !strings.Contains(err.Error(), "same certificate") {
		t.Errorf("err = %v, want the guard's refusal", err)
	}
	taken(t, m.Calls, tunnel.YieldFile)
	taken(t, m.Calls, "/usr/local/sbin/ikeward o")
}

func TestOnForcePassesTheGuard(t *testing.T) {
	m := switchMachine("lan")
	if err := switcher(m, nil).On(context.Background(), "lab", floors, true); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+statusLine, "write root "+tunnel.YieldFile+" 644", "root "+onLine)
	if i := slices.Index(m.Calls, "read "+tunnel.For("lab").State); i < slices.Index(m.Calls, "write root "+tunnel.YieldFile+" 644") {
		t.Errorf("read lab's state before the yield, as the guard does: calls = %q", m.Calls)
	}
}

func TestOnGoesBackWhereIkewardOnFails(t *testing.T) {
	m := switchMachine("none")
	m.Results[onLine] = effecttest.Result{Err: exit(1)}
	err := switcher(m, nil).On(context.Background(), "lab", floors, false)
	if err == nil || !strings.Contains(err.Error(), "ikeward on") || !strings.Contains(err.Error(), "exit status 1") ||
		!strings.Contains(err.Error(), "WS_IKEWARD_FLOORS changed since the install, run ws macos ikeward install") {
		t.Errorf("err = %v, want ikeward's error, and install named for a change of the floors", err)
	}
	inOrder(t, m.Calls, "root "+onLine, "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine)
	if _, ok := m.Files[tunnel.YieldFile]; ok {
		t.Error("the way back kept the yield")
	}
}

// A Ctrl-C before ikeward's on, here as the daemon takes the yield, starts no on. One during it
// leaves on to end by itself, and the way back runs after it.
func TestOnGoesBackWhereACtrlCComesBeforeOn(t *testing.T) {
	m := switchMachine("none")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := switcher(m, nil)
	s.Sleep = func(d time.Duration) { switcher(m, nil).Sleep(d); cancel() }
	err := s.On(ctx, "lab", floors, false)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the Ctrl-C", err)
	}
	taken(t, m.Calls, "root "+onLine)
	inOrder(t, m.Calls, "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine)
}

func TestOnRunsIkewardOnToItsEndPastACtrlC(t *testing.T) {
	m := switchMachine("none")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := switcher(m, nil)
	s.M = signalled{m, onLine, cancel}
	if err := s.On(ctx, "lab", floors, false); err != nil {
		t.Fatal(err)
	}
	taken(t, m.Calls, "ikeward off")
}

func TestTheWayBackRunsPastACtrlC(t *testing.T) {
	m := switchMachine("none")
	m.Results[onLine] = effecttest.Result{Err: exit(1)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := switcher(m, nil)
	s.M = signalled{m, onLine, cancel}
	if err := s.On(ctx, "lab", floors, false); err == nil || strings.Contains(err.Error(), "way back failed") {
		t.Errorf("err = %v, want ikeward's error alone", err)
	}
	inOrder(t, m.Calls, "root "+onLine, "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine)
}

func TestOnGoesBackWhereTheYieldFails(t *testing.T) {
	m := switchMachine("none")
	err := ikeward.Switch{M: m, Sleep: func(time.Duration) {}}.On(context.Background(), "lab", floors, false)
	if err == nil || !strings.Contains(err.Error(), "has not taken the yield") {
		t.Errorf("err = %v, want the daemon that did not take the yield", err)
	}
	taken(t, m.Calls, "root "+onLine)
	inOrder(t, m.Calls, "write root "+tunnel.YieldFile+" 644", "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine)
}

func TestOnRefusesAFloorThatIsNoNetwork(t *testing.T) {
	m := switchMachine("none")
	err := switcher(m, nil).On(context.Background(), "lab", []string{"10.20.0.0"}, false)
	if err == nil || !strings.Contains(err.Error(), "'10.20.0.0'") || len(m.Calls) != 0 {
		t.Errorf("err = %v, calls = %q, want the floor named before any call", err, m.Calls)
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
	if err == nil || !strings.Contains(err.Error(), "has not routed its networks again: run ws macos ikeward off again") {
		t.Errorf("err = %v, want one that names the floors that stay, and off again", err)
	}
	if slices.Contains(m.Calls, "root "+offLine) {
		t.Errorf("ran ikeward off before the daemons took the floors back: calls = %q", m.Calls)
	}
}
