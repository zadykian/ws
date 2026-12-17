package kind

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// rootSession is how a run state runs a command as root: with the caller's session dropped.
const rootSession = "-u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS " + systemPath

// hiddenEnv is a machine's env whose run hides two names, and whose ws is at /w/ws.
func hiddenEnv() (Env, *effecttest.Machine) {
	e, m, _, _ := testEnv()
	e.Self, e.Hidden = "/w/ws", []string{"A_TOKEN", "B_TOKEN"}
	return e, m
}

// hidden is the names that hiddenEnv's run hides, as a handed command keeps them.
var hidden = []string{"A_TOKEN", "B_TOKEN"}

// Another program gets no hand-over: the machine drops the hidden names from its env.
func TestRunHandsAnotherProgramNothing(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	const line = "env HOME=/root env " + rootSession + " sh -c x"
	m.Results[line] = effecttest.Result{}
	units := loadState(t, e, "run = { user = \"root\", command = [\"sh\", \"-c\", \"x\"], creates = [\"/x\"] }\n")
	if err := applyOnce(t, units[0].Step); err != nil || !slices.Contains(m.Calls, "run "+line) || m.Handed != nil {
		t.Errorf("apply = %v, calls %q, handed %q; want the command run without the hidden names", err, m.Calls, m.Handed)
	}
}

func TestRunHandsWsTheHiddenNames(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	const line = "env HOME=/root env " + rootSession + " /w/ws x"
	m.Results[line] = effecttest.Result{}
	units := loadState(t, e, "run = { user = \"root\", command = [\"/w/ws\", \"x\"], creates = [\"/x\"] }\n")
	if err := applyOnce(t, units[0].Step); err != nil || !slices.Equal(m.Handed[line], hidden) {
		t.Errorf("apply = %v, handed %q; want ws run with the hidden names", err, m.Handed)
	}
}

// A plan's check hands the names as the run's command does: to ws's own alone.
func TestRunCheckHandsWsAlone(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	const ws, other = "env HOME=/root env " + rootSession + " /w/ws x --check",
		"env HOME=/root env " + rootSession + " sh -c check"
	m.Results[ws], m.Results[other] = effecttest.Result{}, effecttest.Result{}
	for _, spec := range []string{
		"run = { user = \"root\", command = [\"/w/ws\", \"x\"], check = [\"/w/ws\", \"x\", \"--check\"] }\n",
		"run = { user = \"root\", command = [\"sh\", \"-c\", \"x\"], check = [\"sh\", \"-c\", \"check\"] }\n",
	} {
		if _, err := loadState(t, e, spec)[0].Step.Plan(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(m.Handed[ws], hidden) || m.Handed[other] != nil {
		t.Errorf("handed %q; want the names for ws's check alone", m.Handed)
	}
}

func TestGuardHandsWsAlone(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	m.Results["/w/ws check"], m.Results["/usr/bin/check x"] = effecttest.Result{}, effecttest.Result{}
	for _, spec := range []string{"[guard.a]\ncommand = [\"/w/ws\", \"check\"]\n", commandGuard} {
		if err := run(t, e, loadOne(t, e, spec, nil)); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(m.Handed["/w/ws check"], hidden) || m.Handed["/usr/bin/check x"] != nil {
		t.Errorf("handed %q; want the names for ws's check alone", m.Handed)
	}
}

func TestLineHasHandsWsAlone(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	withAccount(m)
	m.Files["/home/u/.bashrc"] = []byte(". /etc/x\n")
	m.Results["/w/ws included"], m.Results["holds"] = effecttest.Result{}, effecttest.Result{}
	for _, has := range []string{"has = [\"/w/ws\", \"included\"]\n", "has = [\"holds\"]\n"} {
		if _, err := loadOne(t, e, lineSpec(has), nil)[0].Step.Plan(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(m.Handed["/w/ws included"], hidden) || m.Handed["holds"] != nil {
		t.Errorf("handed %q; want the names for ws's has alone", m.Handed)
	}
}

// A side that hides nothing hands nothing, even to ws.
func TestNothingHiddenHandsNothing(t *testing.T) {
	t.Parallel()
	e, m := hiddenEnv()
	e.Hidden = nil
	m.Results["/w/ws check"] = effecttest.Result{}
	if err := run(t, e, loadOne(t, e, "[guard.a]\ncommand = [\"/w/ws\", \"check\"]\n", nil)); err != nil || m.Handed != nil {
		t.Errorf("run = %v, handed %q; want none", err, m.Handed)
	}
}
