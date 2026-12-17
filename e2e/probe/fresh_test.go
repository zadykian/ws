package probe

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shownConfig gives what fresh --cmd config show prints for ws's settings and the bindings.
func shownConfig(theme, bindings string) string {
	return `{"theme": "` + theme + `", "check_for_updates": false, "self_update": false,
		"auto_attach": false, "active_keybinding_map": "ws", "editor": {"rulers": [120], "tab_size": 4},
		"keybinding_maps": {"ws": {"bindings": [` + bindings + `]}}}`
}

func TestFreshConfigComparesWhatFreshLoadedWithTheFile(t *testing.T) {
	t.Parallel()
	config := filepath.Join(t.TempDir(), "config.json")
	written := "// ws's header\n{\n  \"keybinding_maps\": { \"ws\": { \"bindings\": [\n" +
		"    { \"key\": \"1\" },\n\t// a comment of its own line\n    { \"key\": \"2\" }\n  ] } }\n}\n"
	if err := os.WriteFile(config, []byte(written), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := FreshConfig(config, shownConfig("JetBrains Dark", `{"key": "1"}, {"key": "2"}`)); err != nil {
		t.Errorf("the config that ws wrote: %v", err)
	}
	for name, c := range map[string]struct{ shown, want string }{
		"a binding short":     {shownConfig("JetBrains Dark", `{"key": "1"}`), "holds 1 bindings"},
		"another theme":       {shownConfig("Dark", `{"key": "1"}, {"key": "2"}`), `theme: got "Dark"`},
		"Fresh's defaults":    {`{"theme": "high-contrast"}`, "check_for_updates: got null, want false"},
		"no JSON at all":      {"Error: no config", "fresh --cmd config show"},
		"a ruler of its own":  {strings.Replace(shownConfig("JetBrains Dark", `{}, {}`), "[120]", "[80]", 1), "rulers: got [80]"},
		"an update left on":   {strings.Replace(shownConfig("JetBrains Dark", `{}, {}`), `"self_update": false`, `"self_update": true`, 1), "self_update: got true"},
		"the defaults' map":   {strings.Replace(shownConfig("JetBrains Dark", `{}, {}`), `_map": "ws"`, `_map": "default"`, 1), `active_keybinding_map: got "default"`},
		"no daemon's setting": {strings.Replace(shownConfig("JetBrains Dark", `{}, {}`), `"auto_attach": false,`, "", 1), "auto_attach: got null"},
	} {
		err := FreshConfig(config, c.shown)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error that holds %q", name, err, c.want)
		}
	}
}

func TestFreshConfigRefusesAFileOfNoBinding(t *testing.T) {
	t.Parallel()
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, []byte("{\"theme\": \"JetBrains Dark\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := FreshConfig(config, shownConfig("JetBrains Dark", ""))
	if err == nil || !strings.Contains(err.Error(), "the file holds no binding") {
		t.Errorf("got %v, want the file's lack of bindings", err)
	}
}

func TestFreshConfigPassesTheTreesConfigLoadedWhole(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../internal/fresh/config.json.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	// Each command that the template fills is a server's path.
	text := regexp.MustCompile(`\{\{[^}]*\}\}`).ReplaceAllString(string(b), `"/usr/local/bin/server"`)
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil { //nolint:gosec // the test's own temp dir
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.Lines(text) {
		if !comment.MatchString(line) {
			kept = append(kept, line)
		}
	}
	if err := FreshConfig(config, strings.Join(kept, "")); err != nil {
		t.Errorf("the tree's config, loaded whole: %v", err)
	}
}
