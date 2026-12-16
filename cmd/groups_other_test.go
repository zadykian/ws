//go:build !darwin

package cmd

import (
	"strings"
	"testing"
)

func TestMacGroupIsUnknownHere(t *testing.T) {
	t.Parallel()
	status, _, stderr := runGroups(fakeProcess(), "macos")
	if status != 2 || !strings.Contains(stderr, `unknown command "macos"`) {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if _, stdout, _ := runGroups(fakeProcess()); strings.Contains(stdout, "\n  client ") {
		t.Errorf("help = %q, want no line for client", stdout)
	}
}
