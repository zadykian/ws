// Package claudecfg holds claude's user settings that ws writes on both sides: the permission sets
// and the choices, as files, and the edits of ~/.claude/settings.json. It installs the toolkit's
// plugins too.
package claudecfg

import (
	"context"
	"embed"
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
	if err != nil {
		return nil, fmt.Errorf("%s %w", f.Path(), err)
	}
	if len(added) == 0 {
		return nil, nil
	}
	return []resource.Change{WriteFile{f, data, report(f.Path(), missing, added)}}, nil
}

// report names the keys added.
func report(path string, created bool, added []string) string {
	if created {
		return "create " + path + " with: " + strings.Join(added, ", ")
	}
	return "add to " + path + " what it lacks: " + strings.Join(added, ", ")
}
