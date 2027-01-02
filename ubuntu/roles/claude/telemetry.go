package claude

import (
	"context"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/handles"
)

// telemetryEnv are the env keys that Telemetry sets. Each OTEL_LOG_ key adds content that claude leaves
// out by default, so that SigNoz holds a session whole. ENABLE_BETA_TRACING_DETAILED stays off: claude
// calls it a debugging mode, outside its spans' schema. OTEL_RESOURCE_INCLUDE_HOST has claude name its
// machine as it starts: a fixed OTEL_RESOURCE_ATTRIBUTES would give a fork its parent's name.
var telemetryEnv = map[string]string{
	"CLAUDE_CODE_ENABLE_TELEMETRY":        "1",
	"OTEL_METRICS_EXPORTER":               "otlp",
	"OTEL_EXPORTER_OTLP_PROTOCOL":         "grpc",
	"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://" + handles.OTLP.Port,
	"OTEL_TRACES_EXPORTER":                "otlp",
	"OTEL_LOGS_EXPORTER":                  "otlp",
	"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
	"OTEL_LOG_TOOL_DETAILS":               "1",
	"OTEL_LOG_USER_PROMPTS":               "1",
	"OTEL_LOG_ASSISTANT_RESPONSES":        "1",
	"OTEL_LOG_TOOL_CONTENT":               "1",
	"OTEL_LOG_RAW_API_BODIES":             "1",
	"OTEL_LOG_MANAGED_SETTINGS":           "1",
	"OTEL_METRICS_INCLUDE_VERSION":        "true",
	"OTEL_METRICS_INCLUDE_ENTRYPOINT":     "true",
	"OTEL_METRICS_INCLUDE_REPOSITORY":     "true",
	"OTEL_RESOURCE_INCLUDE_HOST":          "1",
}

// telemetryRemoved are the env keys that Telemetry removes. A signal's own endpoint or protocol
// would override the general one. The temporality key changes how claude sends its counters. The
// Claude dashboard counts deltas, claude's default, and would show less of cumulative sums
// (ubuntu/roles/signoz/internal/dashboards/dashboards/README.md).
var telemetryRemoved = []string{
	"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
	"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
	"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL",
	"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
	"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
	"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE",
}

// Telemetry sends claude's telemetry to the host's collector. The keys are in claude's user
// settings, not in a shell's rc file, so that a session that no interactive shell started gets them too. The
// file is written only where env changes: claude reorders the keys as it writes the file, so its
// bytes would differ at every run.
type Telemetry struct {
	M    effect.Machine
	User account.User
	// Env is the keys to set, with their values.
	Env map[string]string
}

func (t Telemetry) file() claudecfg.File { return userFile(t.M, t.User) }

// report names the keys set and removed, never the file's other content: it may hold tokens.
func (t Telemetry) report(edit claudecfg.EnvEdit, created bool) string {
	text := "set claude's telemetry in " + t.file().Path()
	if created {
		text = "create " + t.file().Path() + " with claude's telemetry"
	}
	if len(edit.Set) > 0 {
		text += "\n  set: " + strings.Join(edit.Set, ", ")
	}
	if len(edit.Removed) > 0 {
		text += "\n  remove: " + strings.Join(edit.Removed, ", ")
	}
	return text
}

// Plan plans a write where env differs from the file's keys.
func (t Telemetry) Plan(_ context.Context) ([]resource.Change, error) {
	data, missing, err := t.file().Read()
	if err != nil {
		return nil, err
	}
	out, edit, err := claudecfg.MergeEnv(data, t.Env, telemetryRemoved)
	if err != nil {
		return nil, fmt.Errorf("%s %w", t.file().Path(), err)
	}
	if edit.None() && !missing {
		return nil, nil
	}
	return []resource.Change{claudecfg.WriteFile{F: t.file(), Data: out, Report: t.report(edit, missing)}}, nil
}
