package resource_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

// A plan's lines and a run's both print it, so it holds no tense.
func TestCommandNamesTheCommandAlone(t *testing.T) {
	t.Parallel()
	c := resource.Command{Name: "zfs", Args: []string{"create", "ws/a"}}
	if got, want := c.String(), "zfs create ws/a"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}

func TestCommandRunsWithoutSudo(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["zfs list"] = effecttest.Result{}
	m.Results["zfs get all"] = effecttest.Result{Err: errors.New("boom")}
	if err := (resource.Command{M: m, Name: "zfs", Args: []string{"list"}}).Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	err := resource.Command{M: m, Name: "zfs", Args: []string{"get", "all"}}.Apply(t.Context())
	if err == nil || err.Error() != "boom" {
		t.Errorf("Apply = %v; want the bare cause, boom", err)
	}
	if want := []string{"run zfs list", "run zfs get all"}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q, neither through sudo", m.Calls, want)
	}
}
