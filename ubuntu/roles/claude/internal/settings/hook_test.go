package settings

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
)

// rexHook is the group that Rex's setup adds to the file, after claude's own units have run.
const rexHook = `"SessionStart":[{"hooks":[{"type":"command",` +
	`"command":"/bin/sh -c 'rex __internal session-start --agent claude 2>/dev/null || true'","timeout":5}]}]`

// Telemetry writes its own keys and keeps Rex's hook, as Rex's unit runs after it.
func TestTelemetryKeepsRexsHook(t *testing.T) {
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
