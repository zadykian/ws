package cli_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// working is the setup of a side where work runs. The setup takes the flag as the update did.
func working() cli.Setups {
	return cli.Setups{Names: []string{"ws a setup"}, Fixed: true,
		Pick: func(_ effect.Machine, cutWork bool) ([]string, error) {
			if cutWork {
				return []string{"a", "setup", "--cut-work"}, nil
			}
			return []string{"a", "setup"}, nil
		},
		Idle: func(context.Context, effect.Machine) error { return errors.New("a build runs") },
	}
}

func TestUpdateRefusesANewWSWhileWorkRuns(t *testing.T) {
	t.Parallel()
	p, m := updateEnv("v0.9.0", serveRelease(t, "v0.10.0", "new ws"), 0)
	status, stdout, stderr := runUpdateOf(p, working(), true)
	if status != 1 || stdout != "" || !strings.Contains(stderr, "a build runs") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want the work named", status, stdout, stderr)
	}
	if string(m.Files[installed]) != "old ws" || !slices.Equal(m.Calls, []string{"run " + installed + " version"}) {
		t.Errorf("file %q, calls %q; want the old ws, and no call but its version", m.Files[installed], m.Calls)
	}
}

func TestUpdateGoesAheadByCutWorkAndHandsItToTheSetup(t *testing.T) {
	t.Parallel()
	p, m := updateEnv("v0.9.0", serveRelease(t, "v0.10.0", "new ws"), 0)
	m.Results[copied+" version"] = effecttest.Result{Out: []byte("v0.10.0\n")}
	if status, _, stderr := runUpdateOf(p, working(), true, "--cut-work"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if last := m.Calls[len(m.Calls)-1]; string(m.Files[installed]) != "new ws" || last != "exec "+installed+" a setup --cut-work" {
		t.Errorf("file %q, last call %q; want the release, and its setup by the flag", m.Files[installed], last)
	}
}

func TestUpdateOfTheSameReleaseAsksForNoWork(t *testing.T) {
	t.Parallel()
	p, m := updateEnv("v0.10.0", serveRelease(t, "v0.10.0", ""), 0)
	if status, _, stderr := runUpdateOf(p, working(), true); status != 0 {
		t.Fatalf("status = %d, stderr = %q; want the ws kept", status, stderr)
	}
	if last := m.Calls[len(m.Calls)-1]; last != "exec "+installed+" a setup" {
		t.Errorf("the last call is %q, want the setup", last)
	}
}

func TestUpdateOfTheMacHasNoCutWork(t *testing.T) {
	t.Parallel()
	p, m := updateEnv("v0.9.0", serveRelease(t, "v0.10.0", "new ws"), 501)
	status, _, stderr := runUpdate(p, "macos", false, "--cut-work")
	if status != 2 || !strings.Contains(stderr, "unknown flag") || len(m.Calls) != 0 {
		t.Errorf("status = %d, stderr = %q, calls %q; want the flag refused", status, stderr, m.Calls)
	}
	if _, help, _ := runUpdate(p, "macos", false, "--help"); strings.Contains(help, "work runs") {
		t.Errorf("help = %q, want no word of work", help)
	}
}
