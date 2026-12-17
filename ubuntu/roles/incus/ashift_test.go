package incus

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestAshiftUnderTwelveIsRaised(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[AshiftParameter] = []byte("9\n")
	changes, err := Ashift(m).Plan(t.Context())
	if err != nil || len(changes) != 1 || changes[0].String() != "raise zfs's ashift floor from 9 to 12" {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil || string(m.Files[AshiftParameter]) != "12\n" {
		t.Errorf("apply = %v, the parameter holds %q", err, m.Files[AshiftParameter])
	}
	if again, err := Ashift(m).Plan(t.Context()); err != nil || len(again) != 0 {
		t.Errorf("a second plan = %v, %v; want none", again, err)
	}
}

// The option of modprobe.d holds as the pool's create loads the module.
func TestAshiftWithNoModuleChangesNothing(t *testing.T) {
	t.Parallel()
	if changes, err := Ashift(effecttest.NewMachine()).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v; want none", changes, err)
	}
}

func TestAshiftOfTwelveOrMoreChangesNothing(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"12\n", "13\n"} {
		m := effecttest.NewMachine()
		m.Files[AshiftParameter] = []byte(v)
		if changes, err := Ashift(m).Plan(t.Context()); err != nil || len(changes) != 0 {
			t.Errorf("%q: changes = %v, err = %v; want none", v, changes, err)
		}
	}
}
