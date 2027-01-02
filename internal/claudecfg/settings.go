// Package claudecfg holds claude's user settings that ws writes on both sides: the permission sets
// and the choices, as files, and the edits of ~/.claude/settings.json. The choices name the
// toolkit's plugins, which claude installs by itself.
package claudecfg

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/resource"
)

// Files are the permission sets, a file each. mise's merge takes the choices and the held keys from
// files/settings, and needs no copy of them in ws.
//
//go:embed files/settings/permissions
var Files embed.FS

// UserSettings adds to claude's user settings what they lack of a permission set: each rule of its
// allow and deny. mise counts an array that the file has as present, so its merge adds no rule.
// Every value already there stays, as the user's, and so does every other key, as another program's
// hook.
type UserSettings struct {
	File File
	// Files hold files/settings/permissions/NAME.json, a set each, as Files does. Each is a JSON
	// object of the keys it adds.
	Files fs.FS
	// Permissions names the set, a file of Files.
	Permissions string
	// Keys is a JSON object of further keys that a side adds, as a guest's hook, after the set.
	// Nil adds none.
	Keys []byte
	// Marketplaces are the sources by their marketplaces' names, which a side adds under
	// extraKnownMarketplaces after the keys. A name that the file holds keeps the source there.
	Marketplaces map[string]Source
}

// Toolkit is the name of the marketplace that the choices hold, which no side adds another under.
const Toolkit = "zadykian"

// Source is claude's source object of a marketplace that it clones, in YAML as in its settings. Each
// key is a string, as claude drops an entry whose ref is a number.
type Source struct {
	Source string `yaml:"source" json:"source"`
	URL    string `yaml:"url" json:"url,omitempty"`
	Repo   string `yaml:"repo" json:"repo,omitempty"`
	Ref    string `yaml:"ref" json:"ref,omitempty"`
	Path   string `yaml:"path" json:"path,omitempty"`
}

// Plan adds the set in memory and plans a write where that changes anything. Its report names the
// keys, never a value of the file's: it may hold tokens.
func (s UserSettings) Plan(context.Context) ([]resource.Change, error) {
	set, err := fs.ReadFile(s.Files, "files/settings/permissions/"+s.Permissions+".json")
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return nil, fmt.Errorf("no permission set %q", s.Permissions)
	} else if err != nil {
		return nil, err
	}
	f := s.File
	data, missing, err := f.Read()
	if err != nil {
		return nil, err
	}
	data, added, err := addMissing(data, set)
	if err == nil && s.Keys != nil {
		var more []string
		data, more, err = addMissing(data, s.Keys)
		added = append(added, more...)
	}
	if err == nil && len(s.Marketplaces) > 0 {
		var more []string
		data, more, err = addMarketplaces(data, s.Marketplaces)
		added = append(added, more...)
	}
	if err != nil {
		return nil, fmt.Errorf("%s %w", f.Path(), err)
	}
	if len(added) == 0 {
		return nil, nil
	}
	return []resource.Change{WriteFile{f, data, report(f.Path(), missing, added)}}, nil
}

// addMarketplaces adds each marketplace whose name the settings lack, as addMissing does. One that
// they hold is left out whole: a merge by its keys would make one source of two.
func addMarketplaces(data []byte, sources map[string]Source) ([]byte, []string, error) {
	const key = "extraKnownMarketplaces"
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, nil, err
	}
	var held map[string]json.RawMessage
	if at, ok := settings[key]; ok && json.Unmarshal(at, &held) != nil {
		return nil, nil, errors.New(key + " is not a JSON object")
	}
	lacking := map[string]map[string]Source{}
	for name, source := range sources {
		if _, ok := held[name]; !ok {
			lacking[name] = map[string]Source{"source": source}
		}
	}
	if len(lacking) == 0 {
		return data, nil, nil
	}
	want, err := json.Marshal(map[string]any{key: lacking})
	if err != nil {
		return nil, nil, err
	}
	return addMissing(data, want)
}

func report(path string, created bool, added []string) string {
	if created {
		return "create " + path + " with: " + strings.Join(added, ", ")
	}
	return "add to " + path + " what it lacks: " + strings.Join(added, ", ")
}
