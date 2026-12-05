package claude

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/roles/claude/internal/settings"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	userSettings = "/root/.claude/settings.json"
	writeCall    = `env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin ` +
		`sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh ` + userSettings
)

// settingsMachine is a guest whose user settings the units write through the fake's input.
func settingsMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[writeCall] = effecttest.Result{}
	return m
}

// write plans and applies the parts, and keeps what they wrote as the file.
func write(t *testing.T, m *effecttest.Machine, parts []resource.Resource) {
	for _, p := range parts {
		changes, err := p.Plan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range changes {
			if err := c.Apply(context.Background()); err != nil {
				t.Fatal(err)
			}
			m.Files[userSettings] = []byte(m.Inputs[len(m.Inputs)-1])
		}
	}
}

// written reads the user settings as JSON.
func written(t *testing.T, m *effecttest.Machine) map[string]any {
	var got map[string]any
	if err := json.Unmarshal(m.Files[userSettings], &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// Each set takes the choices' default mode, as the choices go in with every set.
func TestEachSetTakesTheDefaultMode(t *testing.T) {
	for _, set := range []string{"read-only", "developer"} {
		m := settingsMachine()
		write(t, m, []resource.Resource{claudecfg.UserSettings{File: settings.UserFile(m, rootAccount.User), Files: claudecfg.Files, Permissions: set, Cores: 2}})
		permissions, _ := written(t, m)["permissions"].(map[string]any)
		if mode := permissions["defaultMode"]; mode != "auto" {
			t.Errorf("%s: defaultMode %v", set, mode)
		}
	}
}

// The two units edit env in turn: each keeps the other's keys, whichever wrote the file first, and
// the caps stay at the guest's cores. A second run of both changes nothing.
func TestSettingsAndTelemetryKeepEachOthersEnv(t *testing.T) {
	v := values.Default()
	for name, first := range map[string]bool{"settings first": true, "telemetry first": false} {
		m := settingsMachine()
		settings, telemetry := SettingsParts(v, rootAccount, m, nil, nil), TelemetryParts(v, rootAccount, m, nil, nil)
		if first {
			write(t, m, append(settings, telemetry...))
		} else {
			write(t, m, append(telemetry, settings...))
		}
		env, _ := written(t, m)["env"].(map[string]any)
		for key, want := range v.Claude.TelemetryEnv {
			if env[key] != want {
				t.Errorf("%s: %s is %v, want %q", name, key, env[key], want)
			}
		}
		for _, key := range []string{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS", "CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"} {
			if want := strconv.Itoa(claudecfg.Cores()); env[key] != want {
				t.Errorf("%s: %s is %v, want %s", name, key, env[key], want)
			}
		}
		inputs := len(m.Inputs)
		write(t, m, append(settings, telemetry...))
		if len(m.Inputs) != inputs {
			t.Errorf("%s: a second run wrote the file", name)
		}
	}
}
