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

// Toolkit holds where claude lists the toolkit's marketplace, and each of its plugins on at user
// scope (internal/claudecfg/README.md#the-toolkit). claude runs in home, as the units run it. It
// reads toolkit.json of the checkout tree.
func Toolkit(ctx context.Context, claude, home, tree string) error {
	list, err := os.ReadFile(filepath.Join(tree, "internal/claudecfg/files/toolkit.json")) //nolint:gosec // the tree's own file
	if err != nil {
		return err
	}
	var want toolkit
	if err := json.Unmarshal(list, &want); err != nil {
		return fmt.Errorf("toolkit.json: %w", err)
	}
	markets := e2e.Cmd{Args: []string{claude, "plugin", "marketplace", "list", "--json"}, Dir: home}.Run(ctx)
	if err := markets.Exits(0); err != nil {
		return err
	}
	if err := want.listed(markets.Stdout); err != nil {
		return err
	}
	plugins := e2e.Cmd{Args: []string{claude, "plugin", "list", "--json"}, Dir: home}.Run(ctx)
	if err := plugins.Exits(0); err != nil {
		return err
	}
	return want.on(plugins.Stdout)
}

// toolkit is toolkit.json: the marketplace that claude adds, and the plugins it turns on from it.
type toolkit struct {
	Marketplace struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	} `json:"marketplace"`
	Plugins []string `json:"plugins"`
}

// listed holds where claude plugin marketplace list --json names the marketplace from its source.
func (k toolkit) listed(out string) error {
	var markets []struct {
		Name string `json:"name"`
		Repo string `json:"repo"`
	}
	if err := json.Unmarshal([]byte(out), &markets); err != nil {
		return fmt.Errorf("claude plugin marketplace list --json: %w", err)
	}
	for _, m := range markets {
		if m.Name == k.Marketplace.Name && m.Repo == k.Marketplace.Source {
			return nil
		}
	}
	return fmt.Errorf("claude lists no marketplace %s from %s: %s", k.Marketplace.Name, k.Marketplace.Source, out)
}

// on holds where claude plugin list --json names each plugin of the toolkit on at user scope.
func (k toolkit) on(out string) error {
	var plugins []plugin
	if err := json.Unmarshal([]byte(out), &plugins); err != nil {
		return fmt.Errorf("claude plugin list --json: %w", err)
	}
	var errs []error
	for _, name := range k.Plugins {
		id := name + "@" + k.Marketplace.Name
		if !slices.ContainsFunc(plugins, func(p plugin) bool {
			return p.ID == id && p.Scope == "user" && p.Enabled
		}) {
			errs = append(errs, fmt.Errorf("claude lists no plugin %s on at user scope", id))
		}
	}
	return errors.Join(errs...)
}

// plugin is an entry of claude plugin list --json.
type plugin struct {
	ID      string `json:"id"`
	Scope   string `json:"scope"`
	Enabled bool   `json:"enabled"`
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
