package claude

import (
	"encoding/json"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/ubuntu/values"
)

const userSettings = "/root/.claude/settings.json"

// settingsMachine is a guest whose user settings the units write through the fake's input.
func settingsMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	claudecfgtest.ExpectWrite(m, "env -i -C /root HOME=/root "+account.SystemPath, userSettings)
	return m
}

// write plans and applies the parts, and keeps what they wrote as the file.
func write(t *testing.T, m *effecttest.Machine, parts []resource.Resource) {
	for _, p := range parts {
		claudecfgtest.Apply(t, m, userSettings, p)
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

// The two units write the file in turn: each keeps the other's keys, whichever wrote it first. A
// second run of both changes nothing.
func TestSettingsAndTelemetryKeepEachOthersKeys(t *testing.T) {
	t.Parallel()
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
		if permissions, _ := written(t, m)["permissions"].(map[string]any); permissions["allow"] == nil {
			t.Errorf("%s: the set's rules left out", name)
		}
		inputs := len(m.Inputs)
		write(t, m, append(settings, telemetry...))
		if len(m.Inputs) != inputs {
			t.Errorf("%s: a second run wrote the file", name)
		}
	}
}
