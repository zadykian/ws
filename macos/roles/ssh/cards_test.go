package ssh_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
)

// shMachine runs the user's sh for real, with the paths of the user v under home.
type shMachine struct {
	*effecttest.Machine
	real effect.Machine
	home string
}

func (m shMachine) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if len(args) < 2 || args[1] != "sh" {
		return m.Machine.Run(ctx, name, args...)
	}
	here := make([]string, len(args))
	for i, a := range args {
		here[i] = strings.ReplaceAll(a, "/Users/v", m.home)
	}
	return m.real.Run(ctx, name, here...)
}

func (m shMachine) Pass(ctx context.Context, _ bool, name string, args ...string) error {
	_, err := m.Run(ctx, name, args...)
	return err
}

// One unit makes ~/.ssh/ws the user's alone, and mends one that others may enter, as ssh takes a wider
// mode without a word.
func TestSSHSocketsUnitMakesADirectoryOfTheUsersAlone(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh", "ws")
	m := effecttest.NewMachine()
	u := unitNamed(t, unitsBy(t, m, shMachine{m, local.OSMachine{}, home}), "state/ssh-sockets")
	for _, c := range []struct {
		name  string
		wreck func() error
	}{
		{"the first run", func() error { return nil }},
		{"one that others may enter", func() error { return os.Chmod(dir, 0o755) }}, //nolint:gosec // the mode under test
		{"one that was removed", func() error { return os.Remove(dir) }},
	} {
		if err := c.wreck(); err != nil {
			t.Fatal(err)
		}
		p, err := u.Step.Plan(t.Context())
		if err != nil || len(p.Changes) == 0 {
			t.Fatalf("%s: plan = %v, %v; want a run", c.name, p.Changes, err)
		}
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if info, err := os.Stat(dir); err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if got, want := info.Mode(), os.ModeDir|0o700; got != want {
			t.Errorf("%s: %s is %s, want %s", c.name, dir, got, want)
		}
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", c.name, p.Changes, err)
		}
	}
}

// One unit writes the .pub of each card at 0600, again where one is lost, differs or lets others
// read it, and leaves a key of the user's own.
func TestSSHCardsUnitWritesEachCardsPub(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(dir, "id_ed25519.pub")
	if err := os.WriteFile(own, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	u := unitNamed(t, unitsBy(t, m, shMachine{m, local.OSMachine{}, home}), "state/ssh-cards")
	for _, c := range []struct {
		name  string
		wreck func() error
	}{
		{"the first run", func() error { return nil }},
		{"a lost .pub", func() error { return os.Remove(filepath.Join(dir, "spare.pub")) }},
		{"another key's .pub", func() error { return os.WriteFile(filepath.Join(dir, "nano.pub"), []byte("x\n"), 0o600) }},
		{"a .pub that others read", func() error { return os.Chmod(filepath.Join(dir, "spare.pub"), 0o644) }}, //nolint:gosec // the mode under test
	} {
		if err := c.wreck(); err != nil {
			t.Fatal(err)
		}
		p, err := u.Step.Plan(t.Context())
		if err != nil || len(p.Changes) == 0 {
			t.Fatalf("%s: plan = %v, %v; want a run", c.name, p.Changes, err)
		}
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", c.name, p.Changes, err)
		}
		for file, want := range map[string]string{"nano.pub": "ssh-ed25519 AAAAnano\n", "spare.pub": "ssh-ed25519 AAAAspare\n", "id_ed25519.pub": "mine\n"} {
			if got, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(got) != want { //nolint:gosec // the test's own file
				t.Errorf("%s: %s = %q, %v; want %q", c.name, file, got, err, want)
			}
			if info, err := os.Stat(filepath.Join(dir, file)); err != nil {
				t.Errorf("%s: %v", c.name, err)
			} else if mode := info.Mode().Perm(); mode != 0o600 {
				t.Errorf("%s: %s has mode %o, want 600", c.name, file, mode)
			}
		}
	}
}
