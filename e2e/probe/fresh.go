package probe

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// comment matches a line of Fresh's config that holds a comment alone, which JSON does not take.
var comment = regexp.MustCompile(`^[[:space:]]*//`)

// FreshConfig holds where shown is the config that ws wrote to the file config. shown is what
// fresh --cmd config show printed. Fresh reads a malformed file with its defaults and exits 0. So
// a run that passes proves nothing alone: the bindings that Fresh loaded must match the file's.
func FreshConfig(config, shown string) error {
	b, err := os.ReadFile(config) //nolint:gosec // a probe reads the paths that its caller names
	if err != nil {
		return err
	}
	var kept []string
	for line := range strings.Lines(string(b)) {
		if !comment.MatchString(line) {
			kept = append(kept, line)
		}
	}
	var file, loaded map[string]any
	if err := json.Unmarshal([]byte(strings.Join(kept, "")), &file); err != nil {
		return fmt.Errorf("%s less its comments: %w", config, err)
	}
	if err := json.Unmarshal([]byte(shown), &loaded); err != nil {
		return fmt.Errorf("fresh --cmd config show: %w", err)
	}
	return freshLoaded(file, loaded)
}

// freshLoaded compares the config that Fresh loaded with ws's settings and the file's bindings.
func freshLoaded(file, loaded map[string]any) error {
	var errs []error
	for _, c := range []struct {
		path []string
		want any
	}{
		{[]string{"theme"}, "JetBrains Dark"},
		{[]string{"check_for_updates"}, false},
		{[]string{"self_update"}, false},
		{[]string{"auto_attach"}, false},
		{[]string{"active_keybinding_map"}, "ws"},
		{[]string{"editor", "rulers"}, []any{120.0}},
	} {
		if err := same(strings.Join(c.path, "."), lookup(loaded, c.path), c.want); err != nil {
			errs = append(errs, err)
		}
	}
	bindings := []string{"keybinding_maps", "ws", "bindings"}
	written, err := length(lookup(file, bindings))
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("the file's bindings: %w", err))...)
	}
	if written == 0 {
		errs = append(errs, errors.New("the file holds no binding of the map ws"))
	}
	got, err := length(lookup(loaded, bindings))
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("the bindings that Fresh loaded: %w", err))...)
	}
	if got != written {
		errs = append(errs, fmt.Errorf("the map ws holds %d bindings in what Fresh loaded, want the file's %d", got, written))
	}
	return errors.Join(errs...)
}

// length gives a decoded JSON value's length as jq's length does for null, an array, an object and
// a string.
func length(v any) (int, error) {
	switch v := v.(type) {
	case nil:
		return 0, nil
	case []any:
		return len(v), nil
	case map[string]any:
		return len(v), nil
	case string:
		return len([]rune(v)), nil
	}
	return 0, fmt.Errorf("%s has no length", text(v))
}
