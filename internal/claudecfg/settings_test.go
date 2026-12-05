package claudecfg

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	settingsPath = "/home/u/.claude/settings.json"
	writeCall    = `sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh ` + settingsPath
	// capsAt4Report names both caps at the 4 cores of newSettings, as a report does.
	capsAt4Report = "env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS=4, env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=4"
	// capsAt4 is env with both caps at 4, as a file holds it.
	capsAt4 = `"env":{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS":"4","CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS":"4"}`
)

var setFiles = fstest.MapFS{
	"files/settings/permissions/read-only.json": {Data: []byte(`{"permissions":{"allow":["Read"]}}`)},
	"files/settings/choices.json":               {Data: []byte(`{"model":"opus","theme":"dark"}`)},
}

func newSettings(set string) (*effecttest.Machine, UserSettings) {
	m := effecttest.NewMachine()
	m.Results[writeCall] = effecttest.Result{}
	return m, UserSettings{File: File{M: m, Home: "/home/u", Pass: m.PassInput}, Files: setFiles, Permissions: set, Cores: 4}
}

// The plan writes nothing, the run writes the file as its owner, and a second plan finds nothing due.
func TestUserSettingsCreatesTheFile(t *testing.T) {
	m, s := newSettings("read-only")
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 || got[0].String() != "create "+settingsPath+" with: permissions.allow, model, theme, cleanupPeriodDays=90, "+capsAt4Report {
		t.Fatalf("plan: %v %v", got, err)
	}
	if len(m.Inputs) != 0 || strings.Contains(strings.Join(m.Calls, "\n"), "run ") {
		t.Fatalf("the plan ran %q", m.Calls)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 {
		t.Fatalf("written %d times", len(m.Inputs))
	}
	m.Files[settingsPath] = []byte(m.Inputs[0])
	if got, err := s.Plan(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

// A value of the user's stays, and so do the keys of others, such as a hook. The report names keys
// alone.
func TestUserSettingsKeepsWhatIsThere(t *testing.T) {
	m, s := newSettings("read-only")
	m.Files[settingsPath] = []byte(`{"theme":"light","hooks":{"SessionStart":[{"hooks":[]}]},"permissions":{"allow":["Bash(ls:*)"]}}`)
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("plan: %v %v", got, err)
	}
	if text := got[0].String(); text != "add to "+settingsPath+" what it lacks: permissions.allow, model; set cleanupPeriodDays=90, "+capsAt4Report {
		t.Errorf("report %q", text)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	written := m.Inputs[0]
	for _, kept := range []string{`"theme": "light"`, `"SessionStart"`, `"Bash(ls:*)"`, `"Read"`, `"model": "opus"`} {
		if !strings.Contains(written, kept) {
			t.Errorf("%s left out of\n%s", kept, written)
		}
	}
}

func TestUserSettingsRefusesASetItLacks(t *testing.T) {
	for _, set := range []string{"wide", "../choices", ""} {
		_, s := newSettings(set)
		if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "no permission set") {
			t.Errorf("%q: %v", set, err)
		}
	}
}

// A write through a link to no file would make the file it names, so the plan refuses it.
func TestUserSettingsRefusesADanglingLink(t *testing.T) {
	m, s := newSettings("read-only")
	m.Links[settingsPath] = "/nowhere"
	if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "a file that does not exist") {
		t.Errorf("a link to no file: %v", err)
	}
}

func TestUserSettingsRefusesAFileOfAnotherShape(t *testing.T) {
	m, s := newSettings("read-only")
	m.Files[settingsPath] = []byte(`{"permissions":{"allow":"Read"}}`)
	if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), settingsPath+" permissions.allow") {
		t.Fatalf("%v", err)
	}
}

// ws holds cleanupPeriodDays at KeepDays, whatever the file had, where nothing else is due, and a
// second plan finds nothing to do.
func TestUserSettingsHoldsTheCleanupPeriod(t *testing.T) {
	m, s := newSettings("read-only")
	m.Files[settingsPath] = []byte(`{"permissions":{"allow":["Read"]},"model":"opus","theme":"dark","cleanupPeriodDays":7,` + capsAt4 + `}`)
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 || got[0].String() != "set in "+settingsPath+": cleanupPeriodDays=90" {
		t.Fatalf("plan: %v %v", got, err)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.Files[settingsPath] = []byte(m.Inputs[0])
	if got, err := s.Plan(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

// ws holds both caps in env at the cores, whatever the file had, keeps env's other keys, and a
// second plan finds nothing to do.
func TestUserSettingsHoldsTheCaps(t *testing.T) {
	m, s := newSettings("read-only")
	m.Files[settingsPath] = []byte(`{"permissions":{"allow":["Read"]},"model":"opus","theme":"dark","cleanupPeriodDays":90,` +
		`"env":{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS":"8","OTEL":"x"}}`)
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 || got[0].String() != "set in "+settingsPath+": "+capsAt4Report {
		t.Fatalf("plan: %v %v", got, err)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.Files[settingsPath] = []byte(m.Inputs[0])
	if !strings.Contains(m.Inputs[0], `"OTEL": "x"`) {
		t.Errorf("env's other key left out of\n%s", m.Inputs[0])
	}
	if got, err := s.Plan(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

// A count below one is no machine's, so the plan refuses it.
func TestUserSettingsRefusesNoCores(t *testing.T) {
	_, s := newSettings("read-only")
	s.Cores = 0
	if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "cores") {
		t.Errorf("no cores: %v", err)
	}
}
