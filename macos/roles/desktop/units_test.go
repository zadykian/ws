package desktop_test

import (
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// specCheck returns the check of state/wallpaper, as units.toml.tmpl gives it.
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
	check := spec.State["wallpaper"].Run.Check
	if len(check) == 0 {
		t.Fatal("units.toml.tmpl holds no check of state/wallpaper")
	}
	return check
}

// TestCheckReadsEachScreen runs the check on canned output of wallpaper get, a line per screen,
// and on a failure. The pipe has no pipefail, so awk's exit alone decides.
func TestCheckReadsEachScreen(t *testing.T) {
	t.Parallel()
	check := specCheck(t)
	const stone = "/System/Library/Desktop Pictures/Solid Colors/Stone.png"
	const other = "/System/Library/Desktop Pictures/Solid Colors/Black.png"
	for _, tc := range []struct {
		name, out string
		status    int
		want      bool
	}{
		{"one screen on Stone", stone + "\n", 0, true},
		{"two screens on Stone", stone + "\n" + stone + "\n", 0, true},
		{"one of two on another", stone + "\n" + other + "\n", 0, false},
		{"another picture", other + "\n", 0, false},
		{"no screen", "", 0, false},
		{"wallpaper exits 1 after Stone's path", stone + "\n", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			text := "#!/bin/sh\ncat <<'END'\n" + tc.out + "END\nexit " + strconv.Itoa(tc.status) + "\n"
			effecttest.WriteProgram(t, dir+"/wallpaper", text)
			cmd := exec.CommandContext(t.Context(), check[0], check[1:]...) //nolint:gosec // the unit's own check, run on a fake
			cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
			if got := cmd.Run() == nil; got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}
