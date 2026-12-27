package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The names come from ssh's config alone, so a path or a word in place of either stops the command
// before it opens a file.
func TestSSHAwaitTakesASocketAndAProcess(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ socket, pid, stderr string }{
		{"../x", "12", "SOCKET"}, {"", "12", "SOCKET"}, {"a1", "", "PID"}, {"a1", "0", "PID"}, {"a1", "12,13", "PID"},
	} {
		m := effecttest.NewMachine()
		p := withEnv(fakeProcess(), map[string]string{"HOME": t.TempDir()})
		p.Machine = m
		status, stdout, stderr := runWs(p, "macos", "ssh", "await", c.socket, c.pid)
		if status == 0 || stdout != "" || !strings.Contains(stderr, c.stderr) || len(m.Calls) != 0 {
			t.Errorf("await %q %q: status = %d, stdout = %q, stderr = %q, calls = %q; want a refusal that names %s",
				c.socket, c.pid, status, stdout, stderr, m.Calls, c.stderr)
		}
	}
}
