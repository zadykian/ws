package cmd

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
)

// TestMacGroups runs the Mac's commands on any system, as no job runs the tests of cmd on a Mac.
func TestMacGroups(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"the root lists macos":                  {nil, "\n  macos "},
		"macos lists setup":                     {[]string{"macos"}, "\n  setup "},
		"unit list names the Mac's roles":       {[]string{"unit", "list", "--help"}, "/opt/ws/macos/roles"},
		"update's help ends in the Mac's setup": {[]string{"update", "--help"}, "ws macos setup.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := fakeProcess()
			status, stdout, stderr := clitest.Run(p, macosGroups(p), "", c.args...)
			if status != 0 || !strings.Contains(stdout, c.want) || stderr != "" {
				t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, c.want)
			}
		})
	}
}
