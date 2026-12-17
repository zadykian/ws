package rex_test

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/rex"
)

// Rex's commands for the config, as root runs them with no session of its own.
const (
	status = "env -i -C /root HOME=/root " + systemPath + " rex server status"
	reload = "env -i -C /root HOME=/root " + systemPath + " rex config reload"
)

const (
	moduleText = "-- the module\n"
	initText   = "dofile(\"/etc/ws/rex.lua\")\n"
)

// sums is the text of the stamp for the module's text and init's, a missing file given as "".
func sums(init string) []byte {
	line := func(text, path string) string { return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(text)), path) }
	return []byte(line(moduleText, rex.Module) + line(init, rex.Init))
}

// configMachine holds both files, and answers the server's status with st and the reload with
// reloaded.
func configMachine(st, reloaded effecttest.Result) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[rex.Module] = []byte(moduleText)
	m.Files[rex.Init] = []byte(initText)
	m.Results[status] = st
	m.Results[reload] = reloaded
	return m
}

func configPlan(t *testing.T, m *effecttest.Machine) ([]string, error) {
	changes, err := rex.Config{M: m, User: account.User{Name: "root", Home: "/root"}}.Plan(t.Context())
	var got []string
	for _, c := range changes {
		got = append(got, step.Headline(c))
	}
	return got, err
}

func applyConfig(t *testing.T, m *effecttest.Machine) error {
	changes, err := rex.Config{M: m, User: account.User{Name: "root", Home: "/root"}}.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if err := c.Apply(t.Context()); err != nil {
			return err
		}
	}
	return nil
}

// A running server reads the files again, and both sums are stamped, so that a second plan is empty.
func TestConfigReloadsARunningServer(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{}, effecttest.Result{})
	if got, err := configPlan(t, m); err != nil || len(got) != 1 || !strings.Contains(got[0], "reload") {
		t.Fatalf("plan = %q, %v; want the reload", got, err)
	}
	if err := applyConfig(t, m); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+reload) {
		t.Errorf("calls %q, want the reload", m.Calls)
	}
	if got := string(m.Files[rex.Stamp]); got != string(sums(initText)) {
		t.Errorf("stamp = %q, want both sums", got)
	}
	if m.Modes[rex.Stamp] != 0o644 {
		t.Errorf("stamp mode = %o, want 644", m.Modes[rex.Stamp])
	}
	if got, err := configPlan(t, m); err != nil || got != nil {
		t.Errorf("second plan = %q, %v; want none", got, err)
	}
}

// Without a server the files are read at its start: no reload runs, and the stamp is written.
func TestConfigStampsWithNoServer(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{Err: effecttest.ExitError(1)}, effecttest.Result{})
	if err := applyConfig(t, m); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(m.Calls, "run "+reload) {
		t.Errorf("calls %q, want no reload", m.Calls)
	}
	if string(m.Files[rex.Stamp]) != string(sums(initText)) {
		t.Errorf("stamp = %q, want both sums", m.Files[rex.Stamp])
	}
}

// A reload that fails leaves no stamp, so the next run tries again.
func TestConfigFailsWhereTheReloadFails(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{}, effecttest.Result{Err: effecttest.ExitError(1)})
	if err := applyConfig(t, m); err == nil {
		t.Error("the reload failed, and the apply did not")
	}
	if _, ok := m.Files[rex.Stamp]; ok {
		t.Error("a failed reload left a stamp")
	}
}

// A status that is neither running nor stopped fails, and runs no reload.
func TestConfigFailsOnAnotherStatus(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{Err: effecttest.ExitError(3)}, effecttest.Result{})
	if err := applyConfig(t, m); err == nil {
		t.Error("status 3 passed")
	}
	if slices.Contains(m.Calls, "run "+reload) {
		t.Errorf("calls %q, want no reload", m.Calls)
	}
	if _, ok := m.Files[rex.Stamp]; ok {
		t.Error("a failed status left a stamp")
	}
}

// A fork runs no server of its own and reads its files at no time: nothing is planned, and no
// command runs.
func TestConfigLeavesAFork(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{}, effecttest.Result{})
	m.Files[handles.ForkMark] = []byte("a-1\n")
	if got, err := configPlan(t, m); err != nil || got != nil {
		t.Errorf("plan = %q, %v; want none", got, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run ") }) {
		t.Errorf("calls %q, want no command", m.Calls)
	}
}

// A change of either file makes the reload due again; a missing file counts as an empty one.
func TestConfigReloadsWhereAFileChanges(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, module, init string }{
		{"module", "-- changed\n", initText},
		{"init", moduleText, "-- changed\n"},
	} {
		m := configMachine(effecttest.Result{}, effecttest.Result{})
		m.Files[rex.Stamp] = sums(initText)
		m.Files[rex.Module], m.Files[rex.Init] = []byte(tc.module), []byte(tc.init)
		if got, err := configPlan(t, m); err != nil || len(got) != 1 {
			t.Errorf("%s: plan = %q, %v; want the reload", tc.name, got, err)
		}
	}
	m := configMachine(effecttest.Result{}, effecttest.Result{})
	delete(m.Files, rex.Init)
	m.Files[rex.Stamp] = sums("")
	if got, err := configPlan(t, m); err != nil || got != nil {
		t.Errorf("a missing init: plan = %q, %v; want none", got, err)
	}
}

// A file that cannot be read fails the plan.
func TestConfigFailsOnAnUnreadableFile(t *testing.T) {
	t.Parallel()
	m := configMachine(effecttest.Result{}, effecttest.Result{})
	m.Root[rex.Module] = m.Root[rex.Init]
	if _, err := configPlan(t, m); err == nil || !strings.Contains(err.Error(), rex.Module) {
		t.Errorf("plan error = %v, want the module's path", err)
	}
}
