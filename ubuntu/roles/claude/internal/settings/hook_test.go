package settings

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// rexHook is the group that Rex's setup adds to the file, after claude's own units have run.
const rexHook = `"SessionStart":[{"hooks":[{"type":"command",` +
	`"command":"/bin/sh -c 'rex __internal session-start --agent claude 2>/dev/null || true'","timeout":5}]}]`

// Telemetry writes its own keys and keeps Rex's hook, as Rex's unit runs after it.
func TestTelemetryKeepsRexsHook(t *testing.T) {
	const path = "/root/.claude/settings.json"
	m := effecttest.NewMachine()
	m.Files[path] = []byte(`{"hooks":{` + rexHook + `}}`)
	m.Results[`env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh `+path] = effecttest.Result{}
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
