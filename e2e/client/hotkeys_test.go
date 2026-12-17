package client

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// hotkey is one of keyboard's hotkeys: on at the parameters of its key, or off.
type hotkey struct {
	id     string
	on     bool
	params []string
}

// hotkeys gives the hotkeys of keyboard's mise file, each an entry of com.apple.symbolichotkeys. One
// turns its ID on with parameters. Another sets the ID's enabled to false.
func hotkeys(text string) []hotkey {
	var found []hotkey
	var domain, value string
	var ids []string
	entry := func() {
		if domain != `"com.apple.symbolichotkeys"` {
			return
		}
		if len(ids) == 2 && ids[1] == "enabled" && value == "false" {
			found = append(found, hotkey{id: ids[0]})
		}
		if _, p, ok := strings.Cut(value, "parameters = ["); len(ids) == 1 && ok && strings.Contains(value, "enabled = true") {
			p, _, _ = strings.Cut(p, "]")
			found = append(found, hotkey{id: ids[0], on: true, params: strings.Fields(strings.ReplaceAll(p, ",", ""))})
		}
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "[") {
			entry()
			domain, value, ids = "", "", nil
		}
		if _, ok := assigned(line, "domain"); ok {
			if f := strings.Fields(line); len(f) > 2 {
				domain = f[2]
			}
		}
		if rest, ok := assigned(line, "path"); ok {
			_, p, _ := strings.Cut(rest, "[")
			p, _, _ = strings.Cut(p, "]")
			ids = nil
			if p = strings.NewReplacer(`"`, "", " ", "").Replace(p); p != "" {
				ids = strings.Split(p, ",")
			}
		}
		if rest, ok := assigned(line, "value"); ok {
			value = strings.TrimLeft(rest, " ")
		}
	}
	entry()
	return found
}

// assigned gives what follows the = of a line that sets the key, as `key = ...`.
func assigned(line, key string) (string, bool) {
	rest, ok := strings.CutPrefix(line, key)
	if !ok {
		return "", false
	}
	return strings.CutPrefix(strings.TrimLeft(rest, " "), "=")
}

// hotkeysHeld reads each of keyboard's hotkeys back: one that it turns on is on at its key, of
// the standard type, and one that it turns off is off. A hotkey reports its first value that
// differs.
func hotkeysHeld(t *testing.T) {
	ctx := t.Context()
	text, err := read("macos/roles/keyboard/mise.macos.toml")
	if err != nil {
		e2e.Error(t, err)
		return
	}
	export := e2e.Run(ctx, "defaults", "export", "com.apple.symbolichotkeys", "-")
	if err := export.Exits(0); err != nil {
		e2e.Error(t, err)
		return
	}
	for _, h := range hotkeys(text) {
		want := [][2]string{{"enabled", "false"}}
		if h.on {
			want = [][2]string{{"enabled", "true"}, {"value.type", "standard"}}
			for i, p := range h.params {
				want = append(want, [2]string{"value.parameters." + strconv.Itoa(i), p})
			}
		}
		for _, w := range want {
			got, _, err := plistValue(ctx, export.Text(), "AppleSymbolicHotKeys."+h.id+"."+w[0])
			if err == nil && got != w[1] {
				err = fmt.Errorf("hotkey %s %s is %q, want %s", h.id, w[0], got, w[1])
			}
			if err != nil {
				e2e.Error(t, err)
				break
			}
		}
	}
}

// layoutAlone holds where the layout's bundle holds the role's files and no other.
func layoutAlone(bundle, role string) error {
	got, err := files(bundle)
	if err != nil {
		return err
	}
	want, err := files(role)
	if err != nil {
		return err
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("%s holds the files %q, want the role's %q alone", bundle, got, want)
	}
	return nil
}

// files gives the regular files under dir, as find -type f lists them, each relative to dir, sorted.
func files(dir string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		paths = append(paths, rel)
		return err
	})
	slices.Sort(paths)
	return paths, err
}

func TestHotkeysReadsEachOfKeyboardsHotkeys(t *testing.T) {
	t.Parallel()
	text, err := read("../../macos/roles/keyboard/mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	on, off := 0, 0
	for _, h := range hotkeys(text) {
		if !h.on {
			off++
			continue
		}
		numbers := len(h.params) == 3
		for _, p := range h.params {
			if _, err := strconv.Atoi(p); err != nil {
				numbers = false
			}
		}
		if !numbers {
			t.Errorf("hotkey %s is on at %q, want three numbers", h.id, h.params)
		}
		on++
	}
	if on != 3 || off != 63 {
		t.Errorf("got %d hotkeys on and %d off, want 3 and 63", on, off)
	}
}

func TestLayoutAloneHoldsWhereTheBundleHoldsTheRolesFilesAlone(t *testing.T) {
	t.Parallel()
	role, bundle := t.TempDir(), t.TempDir()
	for _, dir := range []string{role, bundle} {
		if err := os.MkdirAll(dir+"/Contents/Resources", 0o700); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"Contents/Info.plist", "Contents/Resources/ENG.keylayout"} {
			if err := os.WriteFile(dir+"/"+file, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := layoutAlone(bundle, role); err != nil {
		t.Errorf("a bundle of the role's files alone: %v", err)
	}
	if err := os.WriteFile(bundle+"/Contents/extra", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if layoutAlone(bundle, role) == nil {
		t.Error("a bundle with a file more holds")
	}
	for _, file := range []string{"Contents/extra", "Contents/Info.plist"} {
		if err := os.Remove(bundle + "/" + file); err != nil {
			t.Fatal(err)
		}
	}
	if layoutAlone(bundle, role) == nil {
		t.Error("a bundle with a file less holds")
	}
	if layoutAlone(bundle+"/none", role) == nil {
		t.Error("no bundle holds")
	}
}
