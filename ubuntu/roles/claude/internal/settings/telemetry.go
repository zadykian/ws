package settings

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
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
// settings, not in .bashrc, so that the sessions cld restore sessions starts get them too. The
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

func (t Telemetry) path() string { return t.User.Home + "/.claude/settings.json" }

type writeSettings struct {
	t       Telemetry
	data    []byte
	edit    envEdit
	created bool
}

// String names the keys set and removed, never the file's other content: it may hold tokens.
func (c writeSettings) String() string {
	text := "set claude's telemetry in " + c.t.path()
	if c.created {
		text = "create " + c.t.path() + " with claude's telemetry"
	}
	if len(c.edit.Set) > 0 {
		text += "\n  set: " + strings.Join(c.edit.Set, ", ")
	}
	if len(c.edit.Removed) > 0 {
		text += "\n  remove: " + strings.Join(c.edit.Removed, ", ")
	}
	return text
}

// Apply writes through a link, as into a clone of dotfiles. A new file gets claude's mode, and an
// existing one keeps its own. A missing ~/.claude is made at 0755.
func (c writeSettings) Apply(ctx context.Context) error {
	return c.t.User.PassInput(ctx, c.t.M, c.data, "sh", "-c", `umask 022 && mkdir -p "${1%/*}" && cat >"$1"`, "sh", c.t.path())
}

// Plan edits the settings in memory, and plans a write where env or cleanupPeriodDays differs.
func (t Telemetry) Plan(_ context.Context) ([]resource.Change, error) {
	data, err := t.M.ReadFile(t.path())
	created := errors.Is(err, fs.ErrNotExist)
	if err != nil && !created {
		return nil, err
	}
	var top map[string]jsontext.Value
	if t.CleanupPeriodDays > 0 {
		top = map[string]jsontext.Value{"cleanupPeriodDays": jsontext.Value(strconv.Itoa(t.CleanupPeriodDays))}
	}
	out, edit, err := mergeEnv(data, t.Env, telemetryRemoved, top)
	if err != nil {
		return nil, fmt.Errorf("%s %w", t.path(), err)
	}
	if edit.none() && !created {
		return nil, nil
	}
	return []resource.Change{writeSettings{t, out, edit, created}}, nil
}
