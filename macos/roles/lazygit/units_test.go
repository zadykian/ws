package lazygit_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"go.yaml.in/yaml/v3"
)

const (
	misesDelta = "/Users/v/.local/share/mise/installs/github-dandavison-delta/VERSION/delta"
	configPath = "/Users/v/Library/Application Support/lazygit/config.yml"
)

// runs is the prefix of each line that a state unit runs, with the PATH it gives.
const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c "

// copyLines returns the lines of delta's copy in /usr/local/bin, with mise's path from. The check
// runs as the user, and the copy as root.
func copyLines(from string) (check, cp string) {
	const dst, tmp = "/usr/local/bin/delta", "/usr/local/bin/.delta.new"
	check = runs + "cmp -s \"$1\" " + dst + " && [ \"$(stat -f %u:%g:%Lp " + dst + ")\" = 0:0:755 ] sh " + from
	cp = runs + "test -x \"$1\" && mkdir -p /usr/local/bin && install -o root -g wheel -m 0755 \"$1\" " + tmp +
		" && mv -f " + tmp + " " + dst + " sh " + from
	return check, cp
}

// all is the role's units, in the order of its mise file.
var all = []string{"state/lazygit-delta", "file/lazygit-wrapper", "file/lazygit-config"}

// fakePins is the role's mise.toml that the tests load: lazygit at a version of its own.
const fakePins = "[tools]\n\"github:jesseduffield/lazygit\" = \"VERSION\"\n"

// macUnits loads the role's units as macRole does, with fakePins as the role's mise.toml.
func macUnits(t *testing.T, m *effecttest.Machine, from string) map[string]kind.Unit {
	return macRole(t, m, from, []byte(fakePins))
}

// macRole loads the role's units on a Mac of the user v, with mise's delta at from and pins as the
// role's mise.toml.
func macRole(t *testing.T, m *effecttest.Machine, from string, pins []byte) map[string]kind.Unit {
	fsys := fstest.MapFS{"lazygit/mise.toml": &fstest.MapFile{Data: pins}}
	for _, name := range []string{"units.toml.tmpl", "files/lazygit.tmpl", "files/config.yml.tmpl"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["lazygit/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	m.Dirs["/Users/v/Library"], m.Dirs["/Users/v/Library/Application Support"] = 0o700, 0o700
	m.Owners["/Users/v/Library"], m.Owners["/Users/v/Library/Application Support"] = [2]int{501, 20}, [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		ToolsFiles: []string{"mise.toml", "mise.macos.toml"}, Data: facts.Mac{User: "v", Home: "/Users/v", Lazygit: facts.Lazygit{DeltaFrom: from}}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if got := kind.Names(units); !slices.Equal(got, slices.Sorted(slices.Values(all))) {
		t.Fatalf("units = %v; want %v", got, all)
	}
	byName := map[string]kind.Unit{}
	for _, u := range units {
		byName[u.Name] = u
	}
	return byName
}

// apply plans and applies each unit of the names, in order.
func apply(t *testing.T, us map[string]kind.Unit, names ...string) {
	for _, name := range names {
		p, err := us[name].Step.Plan(t.Context())
		if err == nil {
			err = us[name].Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// The copy runs through sudo where cmp fails, and a second plan changes nothing, with no sudo.
func TestLazygitUnitsCopyMisesDeltaAndWriteTheirFiles(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	check, cp := copyLines(misesDelta)
	m.Results[check] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[cp] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{cp: {check: {}}}
	us := macUnits(t, m, misesDelta)
	apply(t, us, all...)
	if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "root "+cp) {
		t.Errorf("calls = %q, want the check as the user and the copy through sudo", m.Calls)
	}
	template, err := os.ReadFile("files/lazygit.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	wrapper := strings.ReplaceAll(string(template), `{{ tool "github:jesseduffield/lazygit" }}`, "VERSION")
	if got := m.Files["/usr/local/bin/lazygit"]; string(got) != wrapper || m.Modes["/usr/local/bin/lazygit"] != 0o755 {
		t.Errorf("wrapper %q at %o, want the role's template at the pin, at 755", got, m.Modes["/usr/local/bin/lazygit"])
	}
	if owner := m.Owners[configPath]; owner != [2]int{501, 20} {
		t.Errorf("%s owner = %v, want the user's", configPath, owner)
	}
	m.Calls = nil
	for _, name := range all {
		if p, err := us[name].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", name, p.Changes, err)
		}
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "root ") {
			t.Errorf("a plan with the copy in place ran %q, want no sudo", call)
		}
	}
}

// With no delta of mise's, the copy fails, and the other units stand.
func TestDeltaCopyFailsWithNoMiseDelta(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	check, cp := copyLines("")
	m.Results[check] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[cp] = effecttest.Result{Err: effecttest.ExitError(1)}
	us := macUnits(t, m, "")
	u := us["state/lazygit-delta"]
	p, err := u.Step.Plan(t.Context())
	if err == nil {
		err = u.Step.Apply(t.Context(), p)
	}
	if err == nil {
		t.Error("the copy with no delta of mise's passed")
	}
	apply(t, us, "file/lazygit-wrapper", "file/lazygit-config")
}

// The Mac's config opens a link in the browser, as lazygit does on macOS by default.
func TestTheMacsConfigOpensALink(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	us := macUnits(t, m, misesDelta)
	apply(t, us, "file/lazygit-config")
	var c struct {
		OS struct {
			OpenLink string `yaml:"openLink"`
		} `yaml:"os"`
	}
	if err := yaml.Unmarshal(m.Files[configPath], &c); err != nil {
		t.Fatal(err)
	}
	if c.OS.OpenLink != "open {{link}}" {
		t.Errorf("os.openLink is %q, want open {{link}}", c.OS.OpenLink)
	}
}

// The role's own mise.toml, the shared file, pins the lazygit that the wrapper names.
func TestTheMacsPinsNameLazygit(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	apply(t, macRole(t, effecttest.NewMachine(), misesDelta, pins), "file/lazygit-wrapper")
}
