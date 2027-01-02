package power_test

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// specCheck returns the check of state/power-display, as units.toml.tmpl gives it.
func specCheck(t *testing.T) []string {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run struct{ Check []string }
		}
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	check := spec.State["power-display"].Run.Check
	if len(check) == 0 {
		t.Fatal("units.toml.tmpl holds no check of state/power-display")
	}
	return check
}

// TestDisplayCheckReadsTheACSection runs the check on canned output of pmset -g custom, as macOS 26
// prints it: a laptop lists the battery first, and a desktop has the AC section alone.
func TestDisplayCheckReadsTheACSection(t *testing.T) {
	t.Parallel()
	check := specCheck(t)
	const battery = "Battery Power:\n displaysleep         %s\n sleep                1\n"
	const ac = "AC Power:\n Sleep On Power Button 1\n displaysleep         %s\n sleep                0\n"
	for _, tc := range []struct {
		name, out string
		want      bool
	}{
		{"on power, never", fmt.Sprintf(ac, "0"), true},
		{"on power, after ten minutes", fmt.Sprintf(ac, "10"), false},
		{"battery's zero alone", fmt.Sprintf(battery, "0") + fmt.Sprintf(ac, "10"), false},
		{"both zero", fmt.Sprintf(battery, "0") + fmt.Sprintf(ac, "0"), true},
		{"battery after ac", fmt.Sprintf(ac, "10") + fmt.Sprintf(battery, "0"), false},
		{"no setting", "AC Power:\n sleep 0\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			effecttest.WriteProgram(t, dir+"/pmset", "#!/bin/sh\ncat <<'END'\n"+tc.out+"END\n")
			cmd := exec.CommandContext(t.Context(), check[0], check[1:]...) //nolint:gosec // the unit's own check, run on a fake
			cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
			if got := cmd.Run() == nil; got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}
