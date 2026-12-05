// Package settings sets claude's telemetry in its user settings.
package settings

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
)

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
// settings, not in .bashrc, so that a session that no interactive shell started gets them too. The
// file is written only where env or cleanupPeriodDays changes: claude reorders the keys as it
// writes the file, so its bytes would differ at every run.
type Telemetry struct {
	M    effect.Machine
	User account.User
	// Env is the keys to set, with their values.
	Env map[string]string
	// CleanupPeriodDays is the top-level key's value, the days that claude keeps a session's
	// transcript. Zero leaves the key as it stands.
	CleanupPeriodDays int
}

func (t Telemetry) file() claudecfg.File { return UserFile(t.M, t.User) }

// UserFile is the user's settings file, written through the user's account, which runs a command
// as root alone.
func UserFile(m effect.Machine, u account.User) claudecfg.File {
	return claudecfg.File{M: m, Home: u.Home, Pass: func(ctx context.Context, stdin []byte, name string, args ...string) error {
		return u.PassInput(ctx, m, stdin, name, args...)
	}}
}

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

// Plan edits the settings in memory, and plans a write where env or cleanupPeriodDays differs.
func (t Telemetry) Plan(_ context.Context) ([]resource.Change, error) {
	data, created, err := t.file().Read()
	if err != nil {
		return nil, err
	}
	var top map[string]jsontext.Value
	if t.CleanupPeriodDays > 0 {
		top = map[string]jsontext.Value{"cleanupPeriodDays": jsontext.Value(strconv.Itoa(t.CleanupPeriodDays))}
	}
	out, edit, err := claudecfg.MergeEnv(data, t.Env, telemetryRemoved, top)
	if err != nil {
		return nil, fmt.Errorf("%s %w", t.file().Path(), err)
	}
	if edit.None() && !created {
		return nil, nil
	}
	return []resource.Change{claudecfg.WriteFile{F: t.file(), Data: out, Report: t.report(edit, created)}}, nil
}
