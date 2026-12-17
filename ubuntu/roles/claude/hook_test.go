package claude

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/ubuntu/values"
)

// rexHook is the group that Rex's setup adds to the file, after claude's own units have run.
const rexHook = `"SessionStart":[{"hooks":[{"type":"command",` +
	`"command":"/bin/sh -c 'rex __internal session-start --agent claude 2>/dev/null || true'","timeout":5}]}]`

// Telemetry writes its own keys and keeps Rex's hook, as Rex's unit runs after it.
func TestTelemetryKeepsRexsHook(t *testing.T) {
	t.Parallel()
	const path = "/root/.claude/settings.json"
	m := effecttest.NewMachine()
	m.Files[path] = []byte(`{"hooks":{` + rexHook + `}}`)
	claudecfgtest.ExpectWrite(m, rootPrefix, path)
	changes, err := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan: %v %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 {
		t.Fatalf("inputs %q", m.Inputs)
	}
	written := strings.Join(strings.Fields(m.Inputs[0]), "")
	if !strings.Contains(written, strings.Join(strings.Fields(rexHook), "")) || !strings.Contains(written, `"env":{"A":"1"}`) {
		t.Errorf("written %s", m.Inputs[0])
	}
}

// ourHook is the group that the claude role adds, the record hook.
const ourHook = `{"hooks":[{"type":"command","command":"/usr/local/bin/ws ubuntu guest claude record","timeout":5}]}`

// settingsWritten runs the settings' plan over a file, and returns what it writes.
func settingsWritten(t *testing.T, have string) string {
	const path = "/root/.claude/settings.json"
	m := effecttest.NewMachine()
	m.Files[path] = []byte(have)
	claudecfgtest.ExpectWrite(m, rootPrefix, path)
	var written string
	for _, p := range SettingsParts(values.Default(), rootAccount, m, nil, nil) {
		changes, err := p.Plan(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range changes {
			if err := c.Apply(t.Context()); err != nil {
				t.Fatal(err)
			}
			written = m.Inputs[len(m.Inputs)-1]
		}
	}
	m.Files[path] = []byte(written)
	for _, p := range SettingsParts(values.Default(), rootAccount, m, nil, nil) {
		if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 0 {
			t.Errorf("second plan: %v %v", changes, err)
		}
	}
	return strings.Join(strings.Fields(written), "")
}

// ourFlat is ourHook's command with no space, as settingsWritten returns the file.
const ourFlat = "ubuntuguestclauderecord"

// The settings add the record hook after Rex's group and keep Rex's, as Rex's own setup runs after
// them and finds its group by its command.
func TestSettingsAddsTheRecordHookBesideRexs(t *testing.T) {
	t.Parallel()
	got := settingsWritten(t, `{"hooks":{`+rexHook+`}}`)
	rex := strings.Index(got, "rex__internalsession-start")
	if rex < 0 || strings.Count(got, ourFlat) != 1 || strings.Index(got, ourFlat) < rex {
		t.Errorf("Rex's group first and ours after, in %s", got)
	}
}

// Where the hook is there already, with Rex's group after it, the settings add it no second time.
func TestSettingsKeepTheRecordHookOnce(t *testing.T) {
	t.Parallel()
	got := settingsWritten(t, `{"hooks":{"SessionStart":[`+ourHook+`,{"hooks":[{"type":"command","command":"rex","timeout":5}]}]}}`)
	if n := strings.Count(got, ourFlat); n != 1 {
		t.Errorf("the hook is there %d times in %s", n, got)
	}
}
