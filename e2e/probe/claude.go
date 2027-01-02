package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

// ClaudeSettings holds where home's .claude/settings.json holds what a bootstrap merges into it
// (internal/claudecfg/README.md#the-merge). That is each rule of the permission set, the choices
// and the days, and the caps at cores, the side's count of its cores. It reads the files of
// the checkout tree.
func ClaudeSettings(tree, home, set, cores string) error {
	files := filepath.Join(tree, "internal/claudecfg/files/settings")
	got, err := object(filepath.Join(home, ".claude/settings.json"))
	if err != nil {
		return err
	}
	rules, err := object(filepath.Join(files, "permissions", set+".json"))
	if err != nil {
		return err
	}
	choices, err := object(filepath.Join(files, "choices.json"))
	if err != nil {
		return err
	}
	held, err := object(filepath.Join(files, "held.json"))
	if err != nil {
		return err
	}
	return settingsHold(got, rules, choices, held, set, cores)
}

// settingsHold compares the settings with the set's rules, the choices and held.json. held.json's
// caps are a template's text. So it reads their names from it, and their value from cores.
func settingsHold(got, rules, choices, held map[string]any, set, cores string) error {
	var errs []error
	for _, kind := range []string{"allow", "deny"} {
		path := []string{"permissions", kind}
		have, _ := lookup(got, path).([]any)
		want, _ := lookup(rules, path).([]any)
		for _, rule := range want {
			if !slices.Contains(have, rule) {
				errs = append(errs, fmt.Errorf("permissions.%s lacks %s of the set %s", kind, text(rule), set))
			}
		}
	}
	if err := same("cleanupPeriodDays", got["cleanupPeriodDays"], held["cleanupPeriodDays"]); err != nil {
		errs = append(errs, err)
	}
	caps, _ := held["env"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(caps)) {
		if err := same("env."+name, lookup(got, []string{"env", name}), any(cores)); err != nil {
			errs = append(errs, err)
		}
	}
	for path, want := range leaves(choices, nil) {
		if err := same(fmt.Sprint(path), lookup(got, path), want); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// leaves yields the path to each value of v other than an object, and the value, as jq's
// paths(type != "object") does with an array whole.
func leaves(v map[string]any, at []string) func(yield func([]string, any) bool) {
	return func(yield func([]string, any) bool) {
		for _, key := range slices.Sorted(maps.Keys(v)) {
			path := append(slices.Clone(at), key)
			if inner, ok := v[key].(map[string]any); ok {
				for p, x := range leaves(inner, path) {
					if !yield(p, x) {
						return
					}
				}
				continue
			}
			if !yield(path, v[key]) {
				return
			}
		}
	}
}

// Toolkit holds where a start of claude loads each of the toolkit's plugins from the user's settings,
// and claude lists the marketplace (internal/claudecfg/README.md#the-toolkit). The start takes no
// variable that has claude install, and comes first: claude plugin installs what the settings name.
// It reads choices.json of the checkout tree.
func Toolkit(ctx context.Context, claude, home, tree string) error {
	list, err := os.ReadFile(filepath.Join(tree, "internal/claudecfg/files/settings/choices.json")) //nolint:gosec // the tree's own file
	if err != nil {
		return err
	}
	var want toolkit
	if err := json.Unmarshal(list, &want); err != nil {
		return fmt.Errorf("choices.json: %w", err)
	}
	if len(want.Marketplaces) == 0 || len(want.Plugins) == 0 {
		return errors.New("choices.json names no marketplace, or no plugin")
	}
	start := e2e.Cmd{Args: []string{claude, "--setting-sources", "user", "--no-session-persistence",
		"--output-format", "stream-json", "--verbose", "-p", "/usage"}, Dir: home}.Run(ctx)
	if err := start.Exits(0); err != nil {
		return err
	}
	if err := want.loaded(start.Stdout); err != nil {
		return err
	}
	markets := e2e.Cmd{Args: []string{claude, "plugin", "marketplace", "list", "--json"}, Dir: home}.Run(ctx)
	if err := markets.Exits(0); err != nil {
		return err
	}
	return want.listed(markets.Stdout)
}

// toolkit is the part of choices.json that has claude fetch the marketplace, by its name, and turn
// on its plugins, each as NAME@MARKETPLACE.
type toolkit struct {
	Marketplaces map[string]struct {
		Source struct {
			Repo string `json:"repo"`
		} `json:"source"`
	} `json:"extraKnownMarketplaces"`
	Plugins map[string]bool `json:"enabledPlugins"`
}

// listed holds where claude plugin marketplace list --json names each marketplace from its source.
func (k toolkit) listed(out string) error {
	var markets []struct {
		Name string `json:"name"`
		Repo string `json:"repo"`
	}
	if err := json.Unmarshal([]byte(out), &markets); err != nil {
		return fmt.Errorf("claude plugin marketplace list --json: %w", err)
	}
	repos := map[string]string{}
	for _, m := range markets {
		repos[m.Name] = m.Repo
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(k.Marketplaces)) {
		if repo := k.Marketplaces[name].Source.Repo; repo == "" || repos[name] != repo {
			errs = append(errs, fmt.Errorf("claude lists no marketplace %s from %q: %s", name, repo, out))
		}
	}
	return errors.Join(errs...)
}

// loaded holds where the init line of a start's stream-json output names each plugin of the toolkit.
func (k toolkit) loaded(out string) error {
	for line := range strings.Lines(out) {
		var l struct {
			Subtype string   `json:"subtype"`
			Plugins []plugin `json:"plugins"`
		}
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			return fmt.Errorf("claude's stream-json output: %w", err)
		}
		if l.Subtype != "init" {
			continue
		}
		var errs []error
		for _, id := range slices.Sorted(maps.Keys(k.Plugins)) {
			if !slices.Contains(l.Plugins, plugin{Source: id}) {
				errs = append(errs, fmt.Errorf("claude's start loaded no plugin %s", id))
			}
		}
		return errors.Join(errs...)
	}
	return errors.New("claude's start printed no init line")
}

// plugin is an entry of the init line's plugins, whose source is NAME@MARKETPLACE.
type plugin struct {
	Source string `json:"source"`
}

// object reads a JSON object from the file.
func object(path string) (map[string]any, error) {
	b, err := os.ReadFile(path) //nolint:gosec // a probe reads the paths that its caller names
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// lookup gives the value at the path of keys, or nil where an object on the way lacks the key, as
// jq's getpath does.
func lookup(v any, path []string) any {
	for _, key := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[key]
	}
	return v
}

// same returns nil where got equals want, and else an error that names what and prints both.
func same(what string, got, want any) error {
	if reflect.DeepEqual(got, want) {
		return nil
	}
	return fmt.Errorf("%s: got %s, want %s", what, text(got), text(want))
}

// text gives a decoded JSON value as JSON.
func text(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
