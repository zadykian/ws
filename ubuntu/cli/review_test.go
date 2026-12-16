package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// review run exits 64 on a pull request that does not parse, and on a call outside a fork, and is
// hidden, as the fork service alone runs it.
func TestReviewRunExitsWithTheRoundsCode(t *testing.T) {
	t.Parallel()
	for arg, want := range map[string]string{"acme/ws": "not a pull request", "acme/..#1": "not a pull request", "acme/ws#7": "this is no fork"} {
		c := newReviewCmd(enginecli.Env{Machine: effecttest.NewMachine()}, "")
		var errs bytes.Buffer
		c.SetArgs([]string{"run", arg})
		c.SetIn(strings.NewReader("made-up-token\n"))
		c.SetOut(&bytes.Buffer{})
		c.SetErr(&errs)
		err := c.Execute()
		var status engine.ExitStatus
		if !errors.As(err, &status) || status.Code != 64 || !strings.Contains(errs.String()+err.Error(), want) {
			t.Errorf("run %s: %v, %q, want exit 64 and %q", arg, err, errs.String(), want)
		}
	}
	if run, _, err := newReviewCmd(enginecli.Env{}, "").Find([]string{"run"}); err != nil || !run.Hidden {
		t.Errorf("review run is not hidden: %v", err)
	}
}
