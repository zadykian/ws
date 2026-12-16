package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
)

func TestUpdateSetupsFollowTheMiserc(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if args, err := UpdateSetups().Pick(m); err != nil || args != nil {
		t.Errorf("with no miserc: args = %v, err = %v; want no setup", args, err)
	}
	m.Files[setup.MisercPath] = setup.Miserc("guest")
	if args, err := UpdateSetups().Pick(m); err != nil || !reflect.DeepEqual(args, []string{"ubuntu", "guest", "setup"}) {
		t.Errorf("args = %v, err = %v; want the guest's setup", args, err)
	}
	m.Files[setup.MisercPath] = setup.Miserc("host")
	if args, err := UpdateSetups().Pick(m); err != nil || !reflect.DeepEqual(args, []string{"ubuntu", "host", "setup"}) {
		t.Errorf("args = %v, err = %v; want the host's setup", args, err)
	}
}

// A miserc of another env, or of two, is refused with its envs: the side's setup writes it again.
// The env self-contained is one, as an earlier setup wrote it beside the side's.
func TestUpdateSetupsRefuseAMisercOfAnotherEnv(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, envs := range []string{`"macos"`, `"self-contained"`, `"host", "self-contained"`, `"guest", "self-contained"`, `"guest", "host"`} {
		m.Files[setup.MisercPath] = []byte("env = [\"ws\"]\n[env_sets]\nws = [" + envs + "]\n")
		_, err := UpdateSetups().Pick(m)
		if err == nil || !strings.Contains(err.Error(), "guest or host alone") || !strings.Contains(err.Error(), "ws ubuntu host setup") {
			t.Errorf("envs %s: err = %v; want the envs refused, naming the setups", envs, err)
		}
	}
}

func TestUpdateSetupsNameBothSides(t *testing.T) {
	t.Parallel()
	want := []string{"ws ubuntu guest setup", "ws ubuntu host setup"}
	if got := UpdateSetups().Names; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}
