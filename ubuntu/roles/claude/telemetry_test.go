package claude

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
)

var rootUser = account.User{Name: "root", Home: "/root"}

// rootPrefix starts each command that ws runs through root's account.
const rootPrefix = "env -i -C /root HOME=/root " + account.SystemPath

func TestTelemetryPlan(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	claudecfgtest.ExpectWrite(m, rootPrefix, tel.file().Path())
	changes, err := tel.Plan(context.Background())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "create") {
		t.Fatalf("new file: %v %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 || m.Files[tel.file().Path()] != nil {
		t.Fatalf("not written as the user through a command: %q", m.Inputs)
	}
	m.Files[tel.file().Path()] = []byte(m.Inputs[0])
	if changes, err = tel.Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Fatalf("second plan: %v %v", changes, err)
	}
}

// mise's merge holds cleanupPeriodDays, so telemetry leaves it as it stands.
func TestTelemetryLeavesTheCleanupPeriod(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[rootUser.Home+"/.claude/settings.json"] = []byte(`{"env":{"A":"1"},"cleanupPeriodDays":30}`)
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	if changes, err := tel.Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Fatalf("plan: %v %v", changes, err)
	}
}

func TestTelemetryRefusesOtherShape(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[rootUser.Home+"/.claude/settings.json"] = []byte(`[]`)
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	if _, err := tel.Plan(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

// A write through a link to no file would make the file it names, so the plan refuses it.
func TestTelemetryRefusesADanglingLink(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Links[rootUser.Home+"/.claude/settings.json"] = "/nowhere"
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	if changes, err := tel.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "a file that does not exist") || len(changes) != 0 {
		t.Errorf("a link to no file: %v %v", changes, err)
	}
}

// claude sends to the port of the guest's device, which leads to the collector. Each key that claude
// leaves off by default is on, so SigNoz holds a session whole. No key gives a fixed name, as a fork
// holds a copy of its parent's settings.
func TestTelemetrySendsAllThatClaudeLeavesOff(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4317",
		"OTEL_LOG_USER_PROMPTS":       "1", "OTEL_LOG_TOOL_DETAILS": "1",
		"OTEL_LOG_ASSISTANT_RESPONSES": "1", "OTEL_LOG_TOOL_CONTENT": "1",
		"OTEL_LOG_RAW_API_BODIES": "1", "OTEL_LOG_MANAGED_SETTINGS": "1",
		"OTEL_METRICS_INCLUDE_VERSION": "true", "OTEL_METRICS_INCLUDE_ENTRYPOINT": "true",
		"OTEL_METRICS_INCLUDE_REPOSITORY": "true", "OTEL_RESOURCE_INCLUDE_HOST": "1",
	} {
		if telemetryEnv[key] != want {
			t.Errorf("%s = %q, want %q", key, telemetryEnv[key], want)
		}
	}
	if got, has := telemetryEnv["OTEL_RESOURCE_ATTRIBUTES"]; has {
		t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want none", got)
	}
}
