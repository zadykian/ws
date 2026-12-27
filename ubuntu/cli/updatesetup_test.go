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
	if args, err := UpdateSetups().Pick(m, false); err != nil || args != nil {
		t.Errorf("with no miserc: args = %v, err = %v; want no setup", args, err)
	}
	m.Files[setup.MisercPath] = setup.Miserc("guest")
	if args, err := UpdateSetups().Pick(m, false); err != nil || !reflect.DeepEqual(args, []string{"ubuntu", "guest", "setup"}) {
		t.Errorf("args = %v, err = %v; want the guest's setup", args, err)
	}
	m.Files[setup.MisercPath] = setup.Miserc("host")
	if args, err := UpdateSetups().Pick(m, false); err != nil || !reflect.DeepEqual(args, []string{"ubuntu", "host", "setup"}) {
		t.Errorf("args = %v, err = %v; want the host's setup", args, err)
	}
}

// The host's setup asks for work itself, so it takes the flag that the update took. A guest's does
// not ask.
func TestUpdateSetupsHandCutWorkToTheHostsSetupAlone(t *testing.T) {
	t.Parallel()
	for side, want := range map[string][]string{
		"guest": {"ubuntu", "guest", "setup"},
		"host":  {"ubuntu", "host", "setup", "--cut-work"},
	} {
		m := effecttest.NewMachine()
		m.Files[setup.MisercPath] = setup.Miserc(side)
		if args, err := UpdateSetups().Pick(m, true); err != nil || !reflect.DeepEqual(args, want) {
			t.Errorf("%s: args = %v, err = %v; want %v", side, args, err, want)
		}
	}
}

// ws update asks for the work of its own side. Before the first setup it asks nothing.
func TestUpdateSetupsAskForTheWorkOfTheSide(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, side, cgroup, want string }{
		{"no side yet", "", aCommand, ""},
		{"a host at rest", "host", "", ""},
		{"a host whose guest works", "host", aCommand, "main-1: make, pid 50"},
		{"a guest at rest", "guest", "", ""},
		{"a guest that works", "guest", "/system.slice/ws-run-0123456789abcdef.scope", "make, pid 50"},
	} {
		m := effecttest.NewMachine()
		if c.side != "" {
			m.Files[setup.MisercPath] = setup.Miserc(c.side)
		}
		procsOf(m, c.cgroup)
		err := updateSetups(noForks).Idle(t.Context(), m)
		if (err != nil) != (c.want != "") || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

// A miserc of another env, or of two, is refused with its envs: the side's setup writes it again.
// The env self-contained is one, as an earlier setup wrote it beside the side's.
func TestUpdateSetupsRefuseAMisercOfAnotherEnv(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, envs := range []string{`"macos"`, `"self-contained"`, `"host", "self-contained"`, `"guest", "self-contained"`, `"guest", "host"`} {
		m.Files[setup.MisercPath] = []byte("env = [\"ws\"]\n[env_sets]\nws = [" + envs + "]\n")
		_, err := UpdateSetups().Pick(m, false)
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
