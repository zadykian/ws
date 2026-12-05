// Package claudecfgtest holds what the tests of claude's settings share. Its stand-in for the write
// of ~/.claude/settings.json spells no command, and its run keeps what a write took as the file.
package claudecfgtest

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
)

// ExpectWrite lets m take the write of the settings file at path, of any size. prefix starts the
// command where ws runs it through the owner's account, as on a guest, and is empty where ws runs
// as the owner.
func ExpectWrite(m *effecttest.Machine, prefix, path string) {
	cmd := claudecfg.WriteCommand(path, 0)
	start := strings.Join(cmd[:len(cmd)-1], " ") + " "
	if prefix != "" {
		start = prefix + " " + start
	}
	m.Starts[start] = effecttest.Result{}
}

// Apply plans r and applies each change, as resourcetest.ApplyAll does. It keeps what each write
// took on its stdin as the file at path, as the real write leaves it, and returns what each change
// shows. It fails the test where the plan or an apply fails.
func Apply(t testing.TB, m *effecttest.Machine, path string, r resource.Resource) []string {
	changes, err := r.Plan(t.Context())
	if err != nil {
		t.Fatalf("claudecfgtest.Apply: plan: %v", err)
	}
	var shown []string
	for _, c := range changes {
		shown = append(shown, c.String())
		written := len(m.Inputs)
		if err := c.Apply(t.Context()); err != nil {
			t.Fatalf("claudecfgtest.Apply: apply %q: %v", c, err)
		}
		if len(m.Inputs) > written {
			m.Files[path] = []byte(m.Inputs[len(m.Inputs)-1])
		}
	}
	return shown
}
