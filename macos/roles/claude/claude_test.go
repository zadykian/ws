package claude_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/macos/roles/claude"
)

// settingsFile is the user's settings file on a Mac whose home is /Users/v.
const settingsFile = "/Users/v/.claude/settings.json"

// plan returns the reports of the settings' plan, and applies it where apply is set, with the
// written file put back where the fake leaves it in Inputs.
func plan(t *testing.T, m *effecttest.Machine, apply bool) []string {
	claudecfgtest.ExpectWrite(m, "", settingsFile)
	s := claude.Settings(m, "/Users/v")
	if apply {
		return claudecfgtest.Apply(t, m, settingsFile, s)
	}
	changes, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var reports []string
	for _, c := range changes {
		reports = append(reports, c.String())
	}
	return reports
}

// The Mac's claude takes the readonly set, never the developer one, the choices, the days and both
// caps at its cores, and a second run changes nothing.
func TestSettingsWriteTheReadOnlySet(t *testing.T) {
	m := effecttest.NewMachine()
	if got := plan(t, m, true); len(got) != 1 || !strings.HasPrefix(got[0], "create "+settingsFile+" with: ") {
		t.Fatalf("plan = %q, want the file created", got)
	}
	var s struct {
		Permissions struct{ Allow, Deny []string }
		Model       string
		Days        int `json:"cleanupPeriodDays"`
		Env         map[string]string
	}
	if err := json.Unmarshal(m.Files[settingsFile], &s); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.Permissions.Allow, "Read") || slices.Contains(s.Permissions.Allow, "Edit") || len(s.Permissions.Deny) != 0 {
		t.Errorf("permissions = %+v, want readonly's", s.Permissions)
	}
	if s.Model != "opus" || s.Days != 90 {
		t.Errorf("model %q, days %d; want opus, 90", s.Model, s.Days)
	}
	cores := strconv.Itoa(claudecfg.Cores())
	if s.Env["CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS"] != cores || s.Env["CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"] != cores {
		t.Errorf("env = %v, want both caps at %s", s.Env, cores)
	}
	if got := plan(t, m, false); len(got) != 0 {
		t.Errorf("second plan = %q, want none", got)
	}
}

// A value of the user's stays, as on a guest.
func TestSettingsKeepTheUsersValue(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[settingsFile] = []byte(`{"theme": "light"}`)
	plan(t, m, true)
	if !strings.Contains(string(m.Files[settingsFile]), `"theme": "light"`) {
		t.Errorf("file = %s, want the user's theme", m.Files[settingsFile])
	}
}

// mise merges the held keys and the choices into the user's settings, from the shared files, which
// the sources reach through the Mac's conf.d link.
func TestMiseMergesTheHeldKeysAndTheChoices(t *testing.T) {
	claudecfgtest.MergeEntries(t, "mise.macos.toml", "../../mise/conf.d/claude")
}
