package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// modulesFile pins the modules that the host's Caddy is built with, each MODULE@VERSION on a line
// of its own.
const modulesFile = "ubuntu/roles/caddy/files/modules.txt"

// modules bumps each module of modulesFile to the version that Go's proxy names latest. That is
// its newest release, or its newest commit's pseudo-version where it has none. The file holds no
// sum, as Go's checksum database gives it at the build.
func (t *tree) modules(ctx context.Context) error {
	file := filepath.Join(t.root, modulesFile)
	text, err := os.ReadFile(file) //nolint:gosec // the tree's own data file
	if err != nil {
		return err
	}
	lines := strings.Split(string(text), "\n")
	moved := false
	for i, line := range lines {
		if line == "" {
			continue
		}
		name, pin, _ := strings.Cut(line, "@")
		if !semver.IsValid(pin) {
			return fmt.Errorf("%s:%d: %q is no MODULE@VERSION", modulesFile, i+1, line)
		}
		id := "caddy/" + name
		if _, held := holds[id]; held {
			continue
		}
		latest, err := t.latestModule(ctx, name)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		switch semver.Compare(latest, pin) {
		case 1:
			lines[i] = name + "@" + latest
			t.r.moves = append(t.r.moves, move{id: id, old: pin, new: latest})
			moved = true
		case -1:
			t.r.notes = append(t.r.notes, fmt.Sprintf("%s: the proxy's latest version, %s, is older than the pin %s, which stays.", id, latest, pin))
		}
	}
	if !moved {
		return nil
	}
	return os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644) //nolint:gosec // a file of the tree, which git keeps at 0644
}

// latestModule asks the proxy for the latest version of the module name.
func (t *tree) latestModule(ctx context.Context, name string) (string, error) {
	escaped, err := module.EscapePath(name)
	if err != nil {
		return "", err
	}
	url := t.proxy + "/" + escaped + "/@latest"
	body, err := t.gh.get(ctx, url)
	if err != nil {
		return "", err
	}
	var latest struct{ Version string }
	if err := json.Unmarshal(body, &latest); err != nil {
		return "", fmt.Errorf("%s: %w", url, err)
	}
	if !semver.IsValid(latest.Version) {
		return "", fmt.Errorf("%s names no version: %q", url, latest.Version)
	}
	return latest.Version, nil
}
