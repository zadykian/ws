package lazygit_test

import (
	"bytes"
	_ "embed"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

//go:embed config.yml
var config []byte

//go:embed lazygit
var wrapper []byte

func TestTheConfigStartsWithItsHeader(t *testing.T) {
	if !bytes.HasPrefix(config, []byte("# Written by github.com/zadykian/ws,")) {
		t.Error("config.yml lacks the header")
	}
}

// leaves returns the dotted path of each value in the config that is not a map, such as
// git.skipHookPrefixes.
func leaves(t *testing.T) map[string]any {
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
	keys := leaves(t)
	for _, key := range []string{"os.edit", "os.editAtLine", "os.editAtLineAndWait", "os.openDirInEditor"} {
		if v, _ := keys[key].(string); !strings.HasPrefix(v, "fresh ") {
			t.Errorf("%s is %q", key, v)
		}
	}
	if keys["os.editInTerminal"] != true {
		t.Error("os.editInTerminal is not true")
	}
}
