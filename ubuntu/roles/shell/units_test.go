package shell_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// fakePins is the role's mise.toml that the tests load: each tool at a version of its own.
const fakePins = "[tools]\n\"" + atuin + "\" = \"VERSION\"\n\"" + starship + "\" = \"VERSION\"\n"

// role is the shell's spec and the file its units write, as kind.Load finds a role's, with
// fakePins as its mise.toml.
func role(t *testing.T) fstest.MapFS {
	fsys := fstest.MapFS{"shell/mise.toml": &fstest.MapFile{Data: []byte(fakePins)}}
	for _, name := range []string{"units.toml.tmpl", "files/starship.toml", "files/atuin.toml"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["shell/"+name] = &fstest.MapFile{Data: text}
	}
	return fsys
}

// machine is a machine with root's home and /etc/ws, and its env for the default values.
func machine(t *testing.T) (*effecttest.Machine, kind.Env) {
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	m.Dirs["/root"], m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o700, 0o755, 0o755
	return m, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, ToolsFiles: []string{"mise.toml", "mise.guest.toml"}}
}

// units loads the shell's units on e, and keeps those named.
func units(t *testing.T, e kind.Env, names ...string) []kind.Unit {
	all, err := kind.Load(e, role(t))
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(u kind.Unit) bool { return len(names) > 0 && !slices.Contains(names, u.Name) })
}

// write runs the units as ws unit write does.
func write(t *testing.T, e kind.Env, us []kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps(us), e.Out, false)
	return err
}

func changes(t *testing.T, u kind.Unit) []string {
	p, err := u.Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan %s: %v", u.Name, err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

func TestShellUnitsPutTheLinesAtTheTopOfRootsFiles(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Files["/root/.bashrc"] = []byte("# stock\n")
	files := []string{"file/shell-atuin", "file/shell-atuin-config", "file/shell-bashrc-line", "file/shell-env",
		"file/shell-profile-line", "file/shell-starship", "file/shell-starship-config"}
	if got, want := kind.Names(units(t, e)), append(slices.Clone(files), "state/shell-blesh-cache"); !slices.Equal(got, want) {
		t.Fatalf("units = %q, want %q", got, want)
	}
	// The cache's build runs a shell under a pty, which TestBleshCacheIsBuiltForEachTERMAndVersion
	// runs over fakes.
	us := units(t, e, files...)
	if err := write(t, e, us); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/root/.bashrc"]); got != ". /etc/ws/bashrc\n\n# stock\n" {
		t.Errorf(".bashrc = %q, want the line at the top", got)
	}
	if got := string(m.Files["/root/.profile"]); got != ". /etc/ws/profile\n" {
		t.Errorf(".profile = %q, want the line", got)
	}
	for path, source := range map[string]string{"/etc/ws/starship.toml": "files/starship.toml", "/etc/ws/atuin/config.toml": "files/atuin.toml"} {
		config, err := os.ReadFile(source) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Files[path]; string(got) != string(config) {
			t.Errorf("%s = %q, want %s", path, got, source)
		}
	}
	if mode, made := m.Dirs["/etc/ws/atuin"]; !made || mode != 0o755 {
		t.Errorf("/etc/ws/atuin: made %v, mode %o; want root's at 0755", made, mode)
	}
	for _, u := range us {
		if got := changes(t, u); got != nil {
			t.Errorf("second plan of %s = %q, want none", u.Name, got)
		}
	}
}
