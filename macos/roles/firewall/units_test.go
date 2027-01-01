package firewall_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// specCheck returns the check of state/firewall, as units.toml.tmpl gives it.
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
	check := spec.State["firewall"].Run.Check
	if len(check) == 0 {
		t.Fatal("units.toml.tmpl holds no check of state/firewall")
	}
	return check
}

// TestFirewallCheckReadsTheText runs the check's script on canned output of socketfilterfw's
// get options, as macOS 26 prints it in each state. The options exit 0 in each.
func TestFirewallCheckReadsTheText(t *testing.T) {
	t.Parallel()
	check := specCheck(t)
	for _, tc := range []struct {
		name, global, blockAll string
		want                   bool
	}{
		{"both on", "Firewall is blocking all non-essential incoming connections. (State = 2)",
			"Firewall is blocking all non-essential incoming connections.", true},
		{"firewall off", "Firewall is disabled. (State = 0)", "Firewall has block all state set to disabled.", false},
		{"firewall off, block all on", "Firewall is disabled. (State = 0)",
			"Firewall is blocking all non-essential incoming connections.", false},
		{"block all off", "Firewall is enabled. (State = 1)", "Firewall has block all state set to disabled.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fakeText := "#!/bin/sh\ncase \"$1\" in\n--getglobalstate) echo '" + tc.global + "' ;;\n--getblockall) echo '" +
				tc.blockAll + "' ;;\nesac\n"
			fake := dir + "/socketfilterfw"
			effecttest.WriteProgram(t, fake, fakeText)
			script := strings.ReplaceAll(check[2], "/usr/libexec/ApplicationFirewall/socketfilterfw", fake)
			//nolint:gosec // the check's own script, pointed at the fake in the test's directory
			err := exec.CommandContext(t.Context(), check[0], check[1], script).Run()
			if got := err == nil; got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}
