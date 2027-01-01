package client

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// probeRole is the directory of a role that a case adds to the tree, and takes away again.
const probeRole = "/opt/ws/macos/roles/probe"

// writeProbe writes that role's spec, root's as each of the tree's files.
func writeProbe(ctx context.Context, spec string) error {
	if err := e2e.Run(ctx, "sudo", "mkdir", "-p", probeRole).Exits(0); err != nil {
		return err
	}
	return e2e.Cmd{Args: []string{"sudo", "tee", probeRole + "/units.toml.tmpl"}, Stdin: strings.NewReader(spec)}.
		Run(ctx).Exits(0)
}

// terminal runs setup on a terminal, which macOS's script makes, with a unit whose command passes
// on a terminal alone. gh's login needs setup, mise and ws's plugin to pass the terminal on, and is
// off on the runner. The unit leaves a file, as ws fails one whose check does not hold after it ran.
func (m *mac) terminal(t *testing.T) {
	ctx := t.Context()
	saw := t.TempDir() + "/saw"
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Error(t, e2e.Run(ctx, "sudo", "rm", "-rf", probeRole).Exits(0))
	})
	e2e.Fatal(t, writeProbe(ctx, `[state.probe.run]
user = "{{ .User }}"
command = ["sh", "-c", 'test -t 0 && touch "$1"', "sh", "`+saw+`"]
creates = ["`+saw+`"]
`))
	if err := m.traced(setting, "script", "-q", "/dev/null", ws, "macos", "setup", "--in-place").
		Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos setup on a terminal: %w", err))
	}
	if _, err := os.Stat(saw); err != nil {
		e2e.Error(t, fmt.Errorf("a unit's command had no terminal in a setup on one: %w", err))
	}
}
