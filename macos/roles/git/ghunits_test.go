package git_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/git"
)

// ghUnits are the units that ask GitHub.
var ghUnits = []string{"state/gh-login", "state/gh-sign-key"}

func unitNamed(t *testing.T, units []kind.Unit, name string) kind.Unit {
	t.Helper()
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == name })
	if i < 0 {
		t.Fatalf("units %q lack %s", kind.Names(units), name)
	}
	return units[i]
}

// CI's Mac holds no login and no browser, so the units that ask GitHub are off there.
func TestGhUnitsAreOffOnAVirtualMachine(t *testing.T) {
	t.Parallel()
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	units := loadUnits(t, m, facts.Mac{User: "v", Home: "/Users/v", VM: true, Git: facts.Git{Texts: git.Texts{Config: "[gpg]\n"},
		GhFrom: misesGh}}, out)
	for _, name := range ghUnits {
		p, err := unitNamed(t, units, name).Step.Plan(t.Context())
		if err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: plan on a virtual machine = %v, %v; want none", name, p.Changes, err)
		}
	}
	for _, call := range m.Calls {
		if strings.Contains(call, "macos git") {
			t.Errorf("call %q; want none of the units that are off", call)
		}
	}
	if n := len(slices.DeleteFunc(slices.Clone(out.Lines), func(l string) bool { return !strings.Contains(l, "off on this machine") })); n != len(ghUnits) {
		t.Errorf("lines = %q; want one that says each unit is off", out.Lines)
	}
}
