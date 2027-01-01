//go:build !darwin

package cmd

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
)

func runGroups(p cli.Env, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, groups(p), "", args...)
}

func TestMacGroupIsUnknownHere(t *testing.T) {
	t.Parallel()
	status, _, stderr := runGroups(fakeProcess(), "macos")
	if status != 2 || !strings.Contains(stderr, `unknown command "macos"`) {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if _, stdout, _ := runGroups(fakeProcess()); strings.Contains(stdout, "\n  macos ") {
		t.Errorf("help = %q, want no line for macos", stdout)
	}
}
