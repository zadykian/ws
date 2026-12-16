package daemon

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// The wait reads a fork's programs, which are the guest's: what they write is bounded, and
// cloud-init's recoverable error is a boot that is over.
func TestReadyKeepsABoundedOutput(t *testing.T) {
	t.Parallel()
	line := "incus exec a-2 -- sh -c " + incusrole.ReadyScript
	for exit, ok := range map[int]bool{0: true, 2: true, 1: false} {
		m := effecttest.NewMachine()
		m.Streamers = map[string]effecttest.Streamer{line: func(_ context.Context, spec effect.StreamSpec) (int, error) {
			flood := bytes.Repeat([]byte("x"), 1<<20)
			_, _ = spec.Stderr.Write(append([]byte("fork: a forged line\n"), flood...))
			if spec.Stdout != nil {
				_, _ = spec.Stdout.Write(flood)
			}
			return exit, nil
		}}
		err := waitReady(t.Context(), m, "a-2")
		if (err == nil) != ok {
			t.Errorf("exit %d: %v, want ready %v", exit, err, ok)
		}
		// The journal takes the error as one line, so the fork's output forges none.
		if err != nil && strings.Contains(err.Error(), "\n") {
			t.Errorf("exit %d: the error holds the fork's newline", exit)
		}
		if err != nil && len(err.Error()) > outputCap+200 {
			t.Errorf("exit %d: an error of %d bytes, past the cap", exit, len(err.Error()))
		}
	}
}
