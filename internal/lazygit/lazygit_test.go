package lazygit_test

import (
	"bytes"
	_ "embed"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"text/template"

	"go.yaml.in/yaml/v3"
)

//go:embed config.yml.tmpl
var configTemplate string

//go:embed lazygit.tmpl
var wrapper []byte

// sides are the systems that the template renders for, as each side's data names them by OS.
var sides = []string{"linux", "darwin"}

// render fills the template for the system goos, as a side's unit fills it.
func render(t *testing.T, goos string) []byte {
	t.Helper()
	tmpl, err := template.New("config").Option("missingkey=error").Parse(configTemplate)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, struct{ OS string }{goos}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestTheConfigStartsWithItsHeader(t *testing.T) {
	t.Parallel()
	for _, goos := range sides {
		if !bytes.HasPrefix(render(t, goos), []byte("# Written by github.com/zadykian/ws,")) {
			t.Errorf("%s's config lacks the header", goos)
		}
	}
}

// leaves returns the dotted path of each value in the guest's config that is not a map, such as
// git.skipHookPrefixes.
func leaves(t *testing.T) map[string]any {
	return leavesOf(t, render(t, "linux"))
}

// leavesOf returns the leaves of a rendered config.
func leavesOf(t *testing.T, config []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(config, &doc); err != nil {
		t.Fatal(err)
	}
	found := map[string]any{}
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		for k, v := range node {
			if inner, ok := v.(map[string]any); ok {
				walk(prefix+k+".", inner)
				continue
			}
			found[prefix+k] = v
		}
	}
	walk("", doc)
	return found
}

// A commit in lazygit runs the hooks: an empty prefix skips them on no summary, and w is off.
func TestTheConfigKeepsTheHooks(t *testing.T) {
	t.Parallel()
	keys := leaves(t)
	if v, ok := keys["git.skipHookPrefixes"].([]any); !ok || len(v) != 0 {
		t.Errorf("git.skipHookPrefixes is %v, want an empty list", keys["git.skipHookPrefixes"])
	}
	if v := keys["keybinding.files.commitChangesWithoutHook"]; v != "<disabled>" {
		t.Errorf("keybinding.files.commitChangesWithoutHook is %q", v)
	}
}

// A colour attribute holds one colour at most, as #rrggbb, beside lazygit's modifiers.
func TestTheThemeHoldsOneColourAKey(t *testing.T) {
	t.Parallel()
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	modifiers := []string{"bold", "default", "reverse", "underline", "strikethrough"}
	theme := 0
	for path, v := range leaves(t) {
		if !strings.HasPrefix(path, "gui.theme.") {
			continue
		}
		theme++
		attrs, ok := v.([]any)
		if !ok {
			t.Errorf("%s is %T, not a list", path, v)
			continue
		}
		colours := 0
		for _, a := range attrs {
			s, _ := a.(string)
			switch {
			case hex.MatchString(s):
				colours++
			case !slices.Contains(modifiers, s):
				t.Errorf("%s holds %v", path, a)
			}
		}
		if colours != 1 {
			t.Errorf("%s holds %d colours", path, colours)
		}
	}
	if theme != 12 {
		t.Errorf("the theme sets %d keys, want lazygit's 12", theme)
	}
}

// The pager is delta, by its name: each side's role puts it on the PATH.
func TestThePagerIsDelta(t *testing.T) {
	t.Parallel()
	renderers, _ := leaves(t)["git.diffRenderers"].([]any)
	if len(renderers) != 1 {
		t.Fatalf("diffRenderers %v", renderers)
	}
	renderer, _ := renderers[0].(map[string]any)
	if cmd, _ := renderer["command"].(string); !strings.HasPrefix(cmd, "delta ") {
		t.Errorf("diff renderer %q", cmd)
	}
}

// Each edit opens Fresh, which needs lazygit's terminal.
func TestTheEditorIsFresh(t *testing.T) {
	t.Parallel()
	keys := leaves(t)
	for _, key := range []string{"os.edit", "os.editAtLine", "os.editAtLineAndWait", "os.openDirInEditor"} {
		if v, _ := keys[key].(string); !strings.HasPrefix(v, "fresh ") {
			t.Errorf("%s is %q", key, v)
		}
	}
	if keys["os.editInTerminal"] != true {
		t.Error("os.editInTerminal is not true")
	}
	if v := keys["os.editAtLine"]; v != "fresh {{filename}}:{{line}}" {
		t.Errorf("os.editAtLine is %q, want lazygit's placeholders as they are", v)
	}
}

// The Mac's config is the guest's but for the link opener, so the tests of the guest's hold for
// both.
func TestTheSidesDifferInTheLinkOpenerAlone(t *testing.T) {
	t.Parallel()
	guest, mac := leaves(t), leavesOf(t, render(t, "darwin"))
	if mac["os.openLink"] != "open {{link}}" {
		t.Errorf("the Mac's os.openLink is %q, want lazygit's own for macOS", mac["os.openLink"])
	}
	delete(guest, "os.openLink")
	delete(mac, "os.openLink")
	for _, key := range slices.Sorted(maps.Keys(guest)) {
		if !reflect.DeepEqual(guest[key], mac[key]) {
			t.Errorf("%s: the guest's %v, the Mac's %v", key, guest[key], mac[key])
		}
	}
	if len(guest) != len(mac) {
		t.Errorf("the guest sets %d keys, the Mac %d", len(guest), len(mac))
	}
}
