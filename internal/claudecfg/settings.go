// Package claudecfg holds claude's user settings that ws writes on both sides: the permission sets
// and the choices, as files, and the edits of ~/.claude/settings.json. It installs the toolkit's
// plugins too.
package claudecfg

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/resource"
)

// Files are the permission sets, a file each, and the choices, which UserSettings adds.
//
//go:embed files/settings
var Files embed.FS

// UserSettings adds to claude's user settings what they lack of a permission set and of the
// choices, such as the model and the theme. Every value already there stays, as the user's, and so
// does every other key, as another program's hook. cleanupPeriodDays alone takes ws's KeepDays,
// and claude's two caps on agents in env take Cores.
type UserSettings struct {
	File File
	// Files hold files/settings/permissions/NAME.json, a set each, and files/settings/choices.json,
	// as Files does. Each is a JSON object of the keys it adds.
	Files fs.FS
	// Permissions names the set, a file of Files.
	Permissions string
	// Cores is the count that both caps take: the machine's Cores, or a test's.
	Cores int
}

// parts are the set's keys, then the choices'.
func (s UserSettings) parts() ([]jsontext.Value, error) {
	set, err := fs.ReadFile(s.Files, "files/settings/permissions/"+s.Permissions+".json")
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return nil, fmt.Errorf("no permission set %q", s.Permissions)
	} else if err != nil {
		return nil, err
	}
	choices, err := fs.ReadFile(s.Files, "files/settings/choices.json")
	if err != nil {
		return nil, err
	}
	return []jsontext.Value{set, choices}, nil
}

// Plan adds the parts in memory, holds cleanupPeriodDays at KeepDays and the caps at Cores, and
// plans a write where either changes anything. Its report names the keys, never a value of the
// file's: it may hold tokens.
func (s UserSettings) Plan(context.Context) ([]resource.Change, error) {
	if s.Cores < 1 {
		return nil, fmt.Errorf("claude's caps on agents take no count of %d cores", s.Cores)
	}
	parts, err := s.parts()
	if err != nil {
		return nil, err
	}
	f := s.File
	// The write goes through a link, so a link to no file would make the file it names.
	switch info, err := f.M.Stat(f.Path()); {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case err == nil && info.Link != "" && info.Mode == 0:
		return nil, fmt.Errorf("%s is a symbolic link to a file that does not exist", f.Path())
	}
	data, created, err := f.Read()
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, part := range parts {
		var c []string
		if data, c, err = addMissing(data, part); err != nil {
			return nil, fmt.Errorf("%s %w", f.Path(), err)
		}
		changed = append(changed, c...)
	}
	data, set, err := hold(data, s.Cores)
	if err != nil {
		return nil, fmt.Errorf("%s %w", f.Path(), err)
	}
	if len(changed) == 0 && len(set) == 0 {
		return nil, nil
	}
	return []resource.Change{WriteFile{f, data, report(f.Path(), created, changed, set)}}, nil
}

// report names the keys added, and the held keys set with ws's own values.
func report(path string, created bool, added, set []string) string {
	switch {
	case created:
		return "create " + path + " with: " + strings.Join(append(added, set...), ", ")
	case len(added) == 0:
		return "set in " + path + ": " + strings.Join(set, ", ")
	case len(set) == 0:
		return "add to " + path + " what it lacks: " + strings.Join(added, ", ")
	}
	return "add to " + path + " what it lacks: " + strings.Join(added, ", ") + "; set " + strings.Join(set, ", ")
}
