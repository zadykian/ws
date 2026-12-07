package rex_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/rex"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const (
	moduleSource = "files/ws.lua"
	checkModule  = "rex config check /etc/ws/rex.lua.ws-check"
	checkInit    = "rex config check /root/.config/rex/init.lua.ws-check"
	loadLine     = `dofile("/etc/ws/rex.lua")`
	oursLine     = "-- Written by github.com/zadykian/ws, whose next run replaces any change made here.\n"
)

// The module is the role's file, whole, at 0644, and Rex's own check reads it first. A check that
// refuses fails the unit and leaves the live file.
func TestTheModuleIsTheRolesFileChecked(t *testing.T) {
	want, err := os.ReadFile(moduleSource)
	if err != nil {
		t.Fatal(err)
	}
	m, us := units(t)
	m.Results[checkModule] = effecttest.Result{}
	apply(t, us, "file/rex-module")
	if got := m.Files[rex.Module]; string(got) != string(want) {
		t.Errorf("%s = %q, want the role's file", rex.Module, got)
	}
	if mode := m.Modes[rex.Module]; mode != 0o644 {
		t.Errorf("mode = %o, want 644", mode)
	}
	if !slices.Contains(m.Calls, "root "+checkModule) {
		t.Errorf("calls %q, want the check", m.Calls)
	}

	m, us = units(t)
	m.Files[rex.Module] = []byte(oursLine + "-- old\n")
	m.Results[checkModule] = effecttest.Result{Err: effecttest.ExitError(1)}
	u := rolestest.Unit(t, us, "file/rex-module")
	if err := u.Step.Apply(t.Context(), rolestest.Plan(t, u)); err == nil {
		t.Error("a refused module applied")
	}
	if got := string(m.Files[rex.Module]); got != oursLine+"-- old\n" {
		t.Errorf("live module = %q, want it unchanged", got)
	}
}

// The load line goes at the top of root's init.lua, above the user's text, which stays, and Rex's
// check reads the new text first.
func TestTheLineGoesAtTheTopOfInit(t *testing.T) {
	m, us := units(t)
	users := "rex.bind(\"ctrl+cmd+n\", \"mine\")\n"
	m.Files[rex.Init] = []byte(users)
	m.Results[checkInit] = effecttest.Result{}
	apply(t, us, "file/rex-init")
	if got, want := string(m.Files[rex.Init]), loadLine+"\n\n"+users; got != want {
		t.Errorf("init.lua = %q, want %q", got, want)
	}
	if !slices.Contains(m.Calls, "root "+checkInit) {
		t.Errorf("calls %q, want the check", m.Calls)
	}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/rex-init")); len(got) != 0 {
		t.Errorf("second plan = %q, want none", got)
	}
}

// The spec's files sit at the paths that the config's stamp reads, and the module's load line is
// the one that init.lua gets.
func TestTheSpecNamesTheConfigsPaths(t *testing.T) {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		File map[string]struct {
			Path   string   `toml:"path"`
			Line   string   `toml:"line"`
			LineAt string   `toml:"line_at"`
			Mark   string   `toml:"mark"`
			Check  []string `toml:"check"`
			After  string   `toml:"after"`
		} `toml:"file"`
		State map[string]struct {
			After string `toml:"after"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	module, init := spec.File["rex-module"], spec.File["rex-init"]
	if module.Path != rex.Module || init.Path != rex.Init {
		t.Errorf("paths = %q, %q; want %q, %q", module.Path, init.Path, rex.Module, rex.Init)
	}
	if init.Line != loadLine || init.LineAt != "top" || init.After != "file/rex-module" {
		t.Errorf("file.rex-init = %+v, want the load line at the top, after the module", init)
	}
	if module.Mark != "--" || strings.Join(module.Check, " ") != "rex config check {}" || strings.Join(init.Check, " ") != "rex config check {}" {
		t.Errorf("module %+v, init %+v: want the Lua mark and Rex's check", module, init)
	}
	if got := spec.State["rex-config"].After; got != "file/rex-init" {
		t.Errorf("state.rex-config after %q, want the load line's file", got)
	}
}

// The module names what its actions and its line need, and it calls nothing that Rex's Lua raises.
func TestModuleHoldsTheNamesAndTheLine(t *testing.T) {
	data, err := os.ReadFile(moduleSource)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "-- Written by github.com/zadykian/ws") {
		t.Errorf("first line %q, want ws's mark", strings.SplitN(text, "\n", 2)[0])
	}
	for _, want := range []string{
		`name = "ws_forked_claude"`, `title = "New forked Claude session"`, `rex.bind("ctrl+cmd+n", "ws_forked_claude")`,
		`"session.create"`, "initial_input", `"fork:"`, `"com.superlogical.terminal.shell"`, "foreground",
		`"fork --name "`, `" -- ws ubuntu guest claude session; ws ubuntu guest fork remove "`, `" && rex block rename shell"`,
		`name = "ws_reenter_forks"`, `title = "Re-enter the forked sessions"`, `rex.bind("ctrl+cmd+r", "ws_reenter_forks")`,
		"return ws\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("module lacks %s", want)
		}
	}
	for _, banned := range []string{"io.popen", "os.execute"} {
		if strings.Contains(text, banned) {
			t.Errorf("module holds %s, which Rex raises", banned)
		}
	}
}

// A press in the second of a live session's label does nothing, so the first session's end never
// removes the fork of a second.
func TestModuleRefusesASecondPressInOneSecond(t *testing.T) {
	data, err := os.ReadFile(moduleSource)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	held, made := strings.Index(text, "if ws.held(label) then"), strings.Index(text, `rex.call("session.create"`)
	if held < 0 || made < held || !strings.Contains(text, "label == last") {
		t.Errorf("held check at %d, session.create at %d: want the check first, by the last label", held, made)
	}
}

// The re-entry reads the panes by Rex's own CLI, session by session, as rex block ls takes one
// session for JSON: -A is refused.
func TestModuleReadsPanesByRexsCLI(t *testing.T) {
	data, err := os.ReadFile(moduleSource)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		`"/usr/bin/rex"`, `"ls", "--json"`, `"block", "ls", "-s"`, `"process"`, `"send"`, "rex.json.decode",
		"rex.exec",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("module lacks %s", want)
		}
	}
	if strings.Contains(text, `"-A"`) {
		t.Error(`module passes "-A", which rex block ls refuses with --json`)
	}
}

// The Mac loads this text too, and its Rex is no guest's. The guard refuses a pane whose shell is no
// root's. The re-entry walks a guest's server by /usr/bin/rex, so only a machine that has that file
// defines it.
func TestModuleDefinesReenterOnTheGuestAlone(t *testing.T) {
	data, err := os.ReadFile(moduleSource)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	opens := strings.Index(text, "io.open(rexbin)")
	for _, want := range []string{`name = "ws_reenter_forks"`, `rex.bind("ctrl+cmd+r", "ws_reenter_forks")`} {
		if at := strings.Index(text, want); opens < 0 || at < opens {
			t.Errorf("%s sits at %d, want it after the test of /usr/bin/rex at %d", want, at, opens)
		}
	}
	if at := strings.Index(text, `name = "ws_forked_claude"`); at < 0 || at > opens {
		t.Errorf("ws_forked_claude sits at %d, want it before the test at %d: the Mac has it", at, opens)
	}
	// The three are the definition and the call that opens each action.
	if strings.Count(text, "ws.guest(") != 3 || !strings.Contains(text, "user_id") {
		t.Error("each action calls ws.guest, which reads the shell's user_id")
	}
	if n := strings.Count(text, "pcall(rex.block.call"); n != 1 {
		t.Errorf("the module reads the pane's process at %d sites, want one: ws.process, which a press reads once", n)
	}
}
