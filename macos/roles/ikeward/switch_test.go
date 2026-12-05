package ikeward_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// The lines of ikeward's commands, as the fake keys them.
const (
	statusLine = "/usr/local/sbin/ikeward status"
	onLine     = "/usr/local/sbin/ikeward on"
	offLine    = "/usr/local/sbin/ikeward off"
)

// exit is the error of a command that exits with its status.
type exit int

func (e exit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exit) ExitCode() int { return int(e) }

// switchMachine has ikeward off, each of its commands passing, and lab's daemon loaded at tier.
func switchMachine(tier string) *effecttest.Machine {
	m := withDaemon(effecttest.NewMachine(), tier)
	m.Results[statusLine] = effecttest.Result{Err: exit(5)}
	for _, line := range []string{onLine, offLine} {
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

// switcher is the switch on m, and its output in out.
func switcher(m *effecttest.Machine, out *bytes.Buffer) ikeward.Switch {
	if out == nil {
		out = &bytes.Buffer{}
	}
	return ikeward.Switch{M: m, Out: out}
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

func TestOnReadsTheGuardThenRunsIkewardOn(t *testing.T) {
	m := switchMachine("none")
	if err := switcher(m, nil).On(context.Background(), "lab", false); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+statusLine, "read "+tunnel.For("lab").State, "root "+onLine)
	taken(t, m.Calls, "ikeward off")
	taken(t, m.Calls, "SIGHUP")
	taken(t, m.Calls, tunnel.YieldFile)
}

func TestOnWhileOnChangesNothingAndSkipsTheGuard(t *testing.T) {
	m := switchMachine("lan")
	m.Results[statusLine] = effecttest.Result{Out: []byte("ok\n")}
	var out bytes.Buffer
	if err := switcher(m, &out).On(context.Background(), "lab", false); err != nil {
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
			err := switcher(m, &out).On(context.Background(), "lab", false)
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
	err := switcher(m, nil).On(context.Background(), "lab", false)
	if err == nil || !strings.Contains(err.Error(), "same certificate") {
		t.Errorf("err = %v, want the guard's refusal", err)
	}
	taken(t, m.Calls, tunnel.YieldFile)
	taken(t, m.Calls, "/usr/local/sbin/ikeward o")
}

func TestOnForcePassesTheGuard(t *testing.T) {
	m := switchMachine("lan")
	if err := switcher(m, nil).On(context.Background(), "lab", true); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+statusLine, "root "+onLine)
	taken(t, m.Calls, "read "+tunnel.For("lab").State)
}

func TestOnGoesBackWhereIkewardOnFails(t *testing.T) {
	m := switchMachine("none")
	m.Results[onLine] = effecttest.Result{Err: exit(1)}
	err := switcher(m, nil).On(context.Background(), "lab", false)
	if err == nil || !strings.Contains(err.Error(), "ikeward on") || !strings.Contains(err.Error(), "exit status 1") ||
		!strings.Contains(err.Error(), "WS_IKEWARD_FLOORS changed since the install, run ws macos ikeward install") {
		t.Errorf("err = %v, want ikeward's error, and install named for a change of the floors", err)
	}
	inOrder(t, m.Calls, "root "+onLine, "root "+offLine)
}

// A Ctrl-C before ikeward's on starts no on and no off, as nothing ran.
func TestOnStartsNothingWhereACtrlCComesBeforeOn(t *testing.T) {
	m := switchMachine("none")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := switcher(m, nil).On(ctx, "lab", true)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the Ctrl-C", err)
	}
	taken(t, m.Calls, "root "+onLine)
	taken(t, m.Calls, "root "+offLine)
}

func TestOnRunsIkewardOnToItsEndPastACtrlC(t *testing.T) {
	m := switchMachine("none")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := switcher(m, nil)
	s.M = signalled{m, onLine, cancel}
	if err := s.On(ctx, "lab", false); err != nil {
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
	if err := s.On(ctx, "lab", false); err == nil || strings.Contains(err.Error(), "way back failed") {
		t.Errorf("err = %v, want ikeward's error alone", err)
	}
	inOrder(t, m.Calls, "root "+onLine, "root "+offLine)
}

func TestOffIsOneIkewardOff(t *testing.T) {
	m := switchMachine("none")
	if err := switcher(m, nil).Off(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"root " + offLine}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q alone", m.Calls, want)
	}
}

func TestOffFailsAtIkewardsOffAndNamesOffAgain(t *testing.T) {
	m := switchMachine("none")
	m.Results[offLine] = effecttest.Result{Err: exit(1)}
	err := switcher(m, nil).Off(context.Background())
	if err == nil || !strings.Contains(err.Error(), "run ws macos ikeward off again") {
		t.Errorf("err = %v, want one that names off again", err)
	}
}
