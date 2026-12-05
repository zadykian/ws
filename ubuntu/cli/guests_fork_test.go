package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// noReload is the fork service's reload where a test asks none.
func noReload(context.Context) error { return nil }

// removeOldReloading is removeOldWith with the fork service's reload.
func removeOldReloading(m *effecttest.Machine, u effect.Units, reload func(context.Context) error, answer string) (string, string, error) {
	c := newGuestsCmd(enginecli.Env{Machine: m}, u, reload)
	var out, errs bytes.Buffer
	c.SetArgs([]string{"remove", "old"})
	c.SetIn(strings.NewReader(answer))
	c.SetOut(&out)
	c.SetErr(&errs)
	err := c.Execute()
	return out.String(), errs.String(), err
}

// A guest's end takes its listener of the fork service with it: remove asks the service to read the
// directories again once the guest's is gone. A service that is down only warns.
func TestGuestsRemoveReloadsTheForkService(t *testing.T) {
	m := removeMachine()
	asked := 0
	_, _, err := removeOldReloading(m, &effecttest.Units{}, func(context.Context) error { asked++; return nil }, "yes\n")
	if err != nil || asked != 1 {
		t.Errorf("err = %v, asked %d times, want once", err, asked)
	}
	m = removeMachine()
	out, errs, err := removeOldReloading(m, &effecttest.Units{}, func(context.Context) error { return errors.New("down") }, "yes\n")
	if err != nil || !strings.Contains(errs, "warning: the fork service did not drop") || !strings.Contains(out, "ws macos remove old") {
		t.Errorf("a down service: out %q, errs %q, err %v", out, errs, err)
	}
}
