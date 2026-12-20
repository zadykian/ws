package shell_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/shellcfg"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// fakePins is the role's mise.toml that the tests load: each tool at a version of its own.
const fakePins = "[tools]\n\"" + atuin + "\" = \"VERSION\"\n\"" + starship + "\" = \"VERSION\"\n"

// role is the shell's spec and the file its units write, as kind.Load finds a role's, with
// fakePins as its mise.toml.
func role(t *testing.T) fstest.MapFS {
	fsys := fstest.MapFS{"shell/mise.toml": &fstest.MapFile{Data: []byte(fakePins)}}
	for _, name := range []string{"units.toml.tmpl", "files/starship.toml", "files/atuin.toml", "files/zshrc", "files/guest.zshrc.side",
		"files/host.zshrc.side"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["shell/"+name] = &fstest.MapFile{Data: text}
	}
	return fsys
}

// machine is a guest with root's home and /etc/ws, and its env for the default values.
func machine(t *testing.T) (*effecttest.Machine, kind.Env) {
	return machineOn(t, "guest")
}

// machineOn is machine on the side, host or guest, with that side's values and mise files.
func machineOn(t *testing.T, side string) (*effecttest.Machine, kind.Env) {
	var v any
	var err error
	if side == "host" {
		v, err = values.ParseHost(nil)
	} else {
		v, err = values.Parse(nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	m.Dirs["/root"], m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o700, 0o755, 0o755
	return m, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Side: side,
		ToolsFiles: []string{"mise.toml", "mise." + side + ".toml"}}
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

// The zsh files are ws's whole, and ws's lines go in root's own files: the zshrc's at the end, the
// others at the top. A second plan finds nothing to do.
func TestShellUnitsWriteTheZshFilesAndRootsLines(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Files["/root/.zshrc"] = []byte("# mine\n")
	m.Files["/root/.zprofile"] = []byte("# mine\n")
	files := []string{"file/shell-atuin", "file/shell-atuin-config", "file/shell-env", "file/shell-profile-line",
		"file/shell-starship", "file/shell-starship-config", "file/shell-zprofile-line", "file/shell-zsh-side",
		"file/shell-zshenv-line", "file/shell-zshrc", "file/shell-zshrc-line"}
	us := units(t, e, files...)
	if err := write(t, e, us); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/root/.zshrc":    "# mine\nsource " + shellcfg.Zshrc + "\n",
		"/root/.zprofile": "emulate sh -c '. /etc/profile; . /etc/ws/profile'\n\n# mine\n",
		"/root/.zshenv":   "skip_global_compinit=1\n",
		"/root/.profile":  ". /etc/ws/profile\n",
	} {
		if got := string(m.Files[path]); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for path, source := range map[string]string{
		shellcfg.Zshrc:                     "../../../internal/shellcfg/zshrc",
		shellcfg.Side:                      "files/guest.zshrc.side",
		shellcfg.Starship:                  "files/starship.toml",
		shellcfg.AtuinDir + "/config.toml": "files/atuin.toml",
	} {
		want, err := os.ReadFile(source) //nolint:gosec // a file of the tree, named above
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Files[path]; string(got) != string(want) {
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

// The host takes the guest's zsh units, with its own side, and none that takes bash's files or
// ble.sh away, as the host never had them. A second plan finds nothing to do.
func TestTheHostTakesTheZshUnitsAlone(t *testing.T) {
	t.Parallel()
	m, e := machineOn(t, "host")
	us := units(t, e)
	want := []string{"file/shell-atuin", "file/shell-atuin-config", "file/shell-profile-line", "file/shell-starship",
		"file/shell-starship-config", "file/shell-zprofile-line", "file/shell-zsh-side", "file/shell-zshenv-line",
		"file/shell-zshrc", "file/shell-zshrc-line", "state/shell-login"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Fatalf("the host's units = %q, want %q", got, want)
	}
	m.Results[asRoot+"sh -c getent passwd root | cut -d: -f7"] = effecttest.Result{Out: []byte("/usr/bin/zsh\n")}
	if err := write(t, e, us); err != nil {
		t.Fatal(err)
	}
	side, err := os.ReadFile("files/host.zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files[shellcfg.Side]; string(got) != string(side) {
		t.Errorf("%s = %q, want files/host.zshrc.side", shellcfg.Side, got)
	}
	for _, u := range us {
		if got := changes(t, u); got != nil {
			t.Errorf("second plan of %s = %q, want none", u.Name, got)
		}
	}
}

// bash goes back to Ubuntu's stock: ws's line leaves ~/.bashrc before its file goes, and ble.sh
// goes with its settings, then its cache. A second plan finds nothing to do.
func TestShellReturnsBashToStock(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Files["/root/.bashrc"] = []byte(". /etc/ws/bashrc\n\n# stock\n")
	for _, path := range []string{"/etc/ws/bashrc", "/etc/ws/blesh-cache.bash"} {
		m.Files[path] = []byte(file.Header("#") + "\n")
	}
	m.Dirs["/root/.cache"], m.Dirs["/root/.cache/blesh"] = 0o755, 0o755
	m.Files["/root/.cache/blesh/ws-built"] = []byte("0.4 xterm-rex\n")
	want := []string{"file/shell-bashrc-line", "file/shell-bashrc", "file/shell-blesh-cache-rc", "state/shell-blesh",
		"file/shell-blesh-cache"}
	us := units(t, e, want...)
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q: the line before its file, and the package before its cache", got, want)
	}
	// dpkg's table is the fake's, which apt-get's purge leaves as it stands: the purge's plan alone
	// is read.
	m.Packages = effecttest.Packages{"ble.sh": {Version: "0.4", Status: "ii"}}
	purge := rolestest.Unit(t, us, "state/shell-blesh")
	if got := changes(t, purge); !slices.Equal(got, []string{"purge ble.sh"}) {
		t.Errorf("plan of state/shell-blesh = %q, want ble.sh purged", got)
	}
	m.Packages = effecttest.Packages{}
	if err := write(t, e, us); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/root/.bashrc"]); got != "# stock\n" {
		t.Errorf(".bashrc = %q, want stock's text alone", got)
	}
	for _, path := range []string{"/etc/ws/bashrc", "/etc/ws/blesh-cache.bash", "/root/.cache/blesh/ws-built"} {
		if _, ok := m.Files[path]; ok {
			t.Errorf("%s stayed", path)
		}
	}
	if _, ok := m.Dirs["/root/.cache/blesh"]; ok {
		t.Error("/root/.cache/blesh stayed")
	}
	for _, u := range us {
		if got := changes(t, u); got != nil {
			t.Errorf("second plan of %s = %q, want none", u.Name, got)
		}
	}
}
