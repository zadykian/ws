package incus

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// cloud-init's recoverable error, status 2, is a boot that is over. Another status fails, and its
// error says so within the cap, whatever the instance prints.
func TestABootIsOverByItsStatus(t *testing.T) {
	t.Parallel()
	for exit, over := range map[int]bool{0: true, 2: true, 1: false} {
		m := effecttest.NewMachine()
		m.Streamers = map[string]effecttest.Streamer{readyKey(): func(_ context.Context, spec effect.StreamSpec) (int, error) {
			flood := bytes.Repeat([]byte("x"), 1<<20)
			_, _ = spec.Stderr.Write(append([]byte("fork: a forged line\n"), flood...))
			if spec.Stdout != nil {
				_, _ = spec.Stdout.Write(flood)
			}
			return exit, nil
		}}
		err := Exec{M: m, Name: "lab"}.WaitReady(t.Context())
		if (err == nil) != over {
			t.Errorf("exit %d: %.200v, want the boot over %v", exit, err, over)
		}
		if err == nil {
			continue
		}
		// A journal takes the error as one line, so the instance's output forges none.
		if text := err.Error(); strings.Contains(text, "\n") || !strings.Contains(text, "lab") || len(text) > outputCap+200 {
			t.Errorf("exit %d: an error of %d bytes, %.100q, want one line that names lab within the cap", exit, len(text), text)
		}
	}
}
