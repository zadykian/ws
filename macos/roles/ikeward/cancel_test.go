package ikeward_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

// atPrompt is a machine whose context ends during ikeward's status, as a Ctrl-C at sudo's prompt
// does. The call ends as the fake's result for it says: sudo's 1, or a kill.
type atPrompt struct {
	*effecttest.Machine
	cancel context.CancelFunc
}

func (a atPrompt) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := a.Machine.RunRoot(ctx, name, args...)
	if strings.Join(append([]string{name}, args...), " ") == statusLine {
		a.cancel()
	}
	return out, err
}

// promptEnds are the ways a Ctrl-C at sudo's prompt ends the status: sudo's exit 1, and a kill.
var promptEnds = map[string]error{"sudo's 1": exit(1), "a kill": errors.New("signal: interrupt")}

func TestOnReturnsACtrlCAtSudosPromptAsItIs(t *testing.T) {
	for name, end := range promptEnds {
		m := switchMachine("none")
		m.Results[statusLine] = effecttest.Result{Out: []byte("sudo: a password is required\n"), Err: end}
		ctx, cancel := context.WithCancel(context.Background())
		var out bytes.Buffer
		err := ikeward.Switch{M: atPrompt{m, cancel}, Out: &out}.On(ctx, "lab", floors, false)
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "failing") || out.Len() > 0 {
			t.Errorf("%s: err = %v, out = %q; want context.Canceled alone", name, err, out.String())
		}
		taken(t, m.Calls, "ikeward on")
	}
}

func TestReadyReturnsACtrlCAtSudosPromptAsItIs(t *testing.T) {
	for name, end := range promptEnds {
		m := installed()
		m.Results[statusLine] = effecttest.Result{Out: []byte("sudo: a password is required\n"), Err: end}
		ctx, cancel := context.WithCancel(context.Background())
		var out bytes.Buffer
		i := installer(withTools(m), &out)
		i.M = atPrompt{m, cancel}
		err := i.Ready(ctx)
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "not off") || out.Len() > 0 {
			t.Errorf("%s: err = %v, out = %q; want context.Canceled alone", name, err, out.String())
		}
	}
}
