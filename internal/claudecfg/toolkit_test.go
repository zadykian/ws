package claudecfg

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/resourcetest"
)

const (
	toolkitBin = "/home/v/claude"
	cliPrefix  = "env -u CLAUDE_CONFIG_DIR " + toolkitBin + " plugin "
	listMarket = cliPrefix + "marketplace list --json"
	listPlugin = cliPrefix + "list --json"
	addMarket  = cliPrefix + "marketplace add --json zadykian/toolkit"
)

// enabled lists the toolkit's plugins as claude does, each at user scope, but the skipped one,
// and a built-in plugin beside them.
func enabled(skip string) string {
	items := []string{`{"id":"cc-plugin-verbs@builtin","scope":"user","enabled":true}`}
	for _, p := range []string{"design", "docs", "flow", "lean", "lint"} {
		if p != skip {
			items = append(items, `{"id":"`+p+`@zadykian","version":"7.3.0","scope":"user","enabled":true}`)
		}
	}
	return "[" + strings.Join(items, ",") + "]"
}

// runs are the commands the machine ran, without its reads.
func runs(m *effecttest.Machine) []string {
	var got []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run ") {
			got = append(got, c)
		}
	}
	return got
}

func toolkitOn(m *effecttest.Machine) Toolkit {
	return Toolkit{M: m, CLI: CLI{Bin: toolkitBin, Output: m.Run}}
}

func headlines(t *testing.T, tk Toolkit) []string {
	changes, err := tk.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range changes {
		got = append(got, c.String())
	}
	return got
}

// The plan adds the marketplace and installs each plugin that claude does not list as enabled at
// user scope, and nothing where all are.
func TestToolkitPlansWhatClaudeLacks(t *testing.T) {
	t.Parallel()
	const marketplace = `[{"name":"zadykian","source":"github","repo":"zadykian/toolkit"}]`
	cases := []struct {
		name, markets, plugins string
		want                   []string
	}{
		{"none", "[]", "[]", []string{
			"add the plugin marketplace zadykian from zadykian/toolkit",
			"install and enable the plugin design@zadykian for the user", "install and enable the plugin docs@zadykian for the user",
			"install and enable the plugin flow@zadykian for the user", "install and enable the plugin lean@zadykian for the user",
			"install and enable the plugin lint@zadykian for the user",
		}},
		{"all", marketplace, enabled(""), nil},
		{"one missing", marketplace, enabled("lean"), []string{"install and enable the plugin lean@zadykian for the user"}},
		{"one disabled", marketplace, strings.Replace(enabled(""), `"flow@zadykian","version":"7.3.0","scope":"user","enabled":true`,
			`"flow@zadykian","version":"7.3.0","scope":"user","enabled":false`, 1), []string{"install and enable the plugin flow@zadykian for the user"}},
		{"one of a project", marketplace, strings.Replace(enabled(""), `"docs@zadykian","version":"7.3.0","scope":"user"`,
			`"docs@zadykian","version":"7.3.0","scope":"project"`, 1), []string{"install and enable the plugin docs@zadykian for the user"}},
		{"pinned by a project", `[{"name":"zadykian","source":"github","repo":"zadykian/toolkit","ref":"v7.3.0"}]`, enabled(""), nil},
	}
	for _, c := range cases {
		m := effecttest.NewMachine()
		m.Files[toolkitBin] = nil
		m.Results[listMarket] = effecttest.Result{Out: []byte(c.markets)}
		m.Results[listPlugin] = effecttest.Result{Out: []byte(c.plugins)}
		if got := headlines(t, toolkitOn(m)); !slices.Equal(got, c.want) {
			t.Errorf("%s: plan %q, want %q", c.name, got, c.want)
		}
	}
}

// Without claude, as in a dry run on a new machine, the plan names every change and runs nothing.
func TestToolkitWithoutClaudePlansAll(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if got := headlines(t, toolkitOn(m)); len(got) != 6 || len(runs(m)) > 0 {
		t.Errorf("plan %q, calls %q; want six changes and no command", got, runs(m))
	}
}

// A user's list that names the toolkit's own marketplace, at a ref too, adds it once.
func TestToolkitAddsItsOwnMarketplaceOnce(t *testing.T) {
	t.Parallel()
	tk := toolkitOn(effecttest.NewMachine())
	tk.Marketplaces = Marketplaces{{Name: "zadykian", Source: "zadykian/toolkit#v7", Key: "K"}, {Name: "o", Source: "o/o"}}
	got := slices.DeleteFunc(headlines(t, tk), func(h string) bool { return !strings.Contains(h, "marketplace") })
	want := []string{"add the plugin marketplace zadykian from zadykian/toolkit", "add the plugin marketplace o from o/o"}
	if !slices.Equal(got, want) {
		t.Errorf("adds %q, want %q", got, want)
	}
}

// A side whose claude comes later plans nothing without it, and runs nothing.
func TestToolkitThatNeedsClaudeWaitsForIt(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	tk := toolkitOn(m)
	tk.NeedsClaude = true
	if got := headlines(t, tk); len(got) != 0 || len(runs(m)) > 0 {
		t.Errorf("plan %q, calls %q; want none", got, runs(m))
	}
}

// A marketplace of the toolkit's name from another repository fails the plan, as an install would
// take another's plugins.
func TestToolkitRefusesAnotherSource(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[toolkitBin] = nil
	m.Results[listMarket] = effecttest.Result{Out: []byte(`[{"name":"zadykian","source":"github","repo":"other/toolkit"}]`)}
	m.Results[listPlugin] = effecttest.Result{Out: []byte("[]")}
	_, err := toolkitOn(m).Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "from other/toolkit, not zadykian/toolkit") {
		t.Errorf("plan: %v; want the other source named", err)
	}
}

// The run adds the marketplace and lists the marketplaces again, then installs each plugin at user
// scope, which enables it.
func TestToolkitApplyAddsThenInstalls(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[toolkitBin] = nil
	m.Results[listMarket] = effecttest.Result{Out: []byte("[]")}
	m.Results[listPlugin] = effecttest.Result{Out: []byte(enabled("docs"))}
	m.Results[addMarket] = effecttest.Result{Out: []byte(`{"outcome":"ok","marketplace":"zadykian"}` + "\n")}
	m.Results[cliPrefix+"install --json --scope user docs@zadykian"] = effecttest.Result{Out: []byte(`{"outcome":"ok"}`)}
	resourcetest.ApplyAll(t, toolkitOn(m))
	want := []string{"run " + listMarket, "run " + listPlugin, "run " + addMarket, "run " + listMarket,
		"run " + cliPrefix + "install --json --scope user docs@zadykian"}
	if got := runs(m); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
}

// A marketplace that names itself otherwise fails the run: claude keeps it under that name, and
// the plugins' ids would name no marketplace.
func TestToolkitAddChecksTheName(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[addMarket] = effecttest.Result{Out: []byte(`{"marketplace":"other"}` + "\n")}
	changes, err := toolkitOn(m).Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := changes[0].Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "names itself other, not zadykian") {
		t.Errorf("apply: %v; want the name refused", err)
	}
}
