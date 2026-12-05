// Package settings sets up claude's user settings and its telemetry in them.
package settings

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// UserSettings adds to claude's user settings what they lack of a permission set and of the role's
// choices, such as the model and the theme. Every value already there stays, as the user's, and so
// does every other key, as env, which Telemetry writes, and another program's hook.
type UserSettings struct {
	M    effect.Machine
	User account.User
	// Files are the role's files: files/settings/permissions/NAME.json, a set each, and
	// files/settings/choices.json. Each is a JSON object of the keys it adds.
	Files fs.FS
	// Permissions names the set, as WS_CLAUDE_PERMISSIONS does.
	Permissions string
}

func (s UserSettings) file() file { return file{s.M, s.User} }

// parts are the set's keys, then the choices'.
func (s UserSettings) parts() ([]jsontext.Value, error) {
	set, err := fs.ReadFile(s.Files, "files/settings/permissions/"+s.Permissions+".json")
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return nil, fmt.Errorf("WS_CLAUDE_PERMISSIONS: the role holds no permission set %q", s.Permissions)
	} else if err != nil {
		return nil, err
	}
	choices, err := fs.ReadFile(s.Files, "files/settings/choices.json")
	if err != nil {
		return nil, err
	}
	return []jsontext.Value{set, choices}, nil
}

// Plan adds the parts in memory, and plans a write where they add anything. Its report names the
// keys, never a value of the file's: it may hold tokens.
func (s UserSettings) Plan(context.Context) ([]resource.Change, error) {
	parts, err := s.parts()
	if err != nil {
		return nil, err
	}
	f := s.file()
	// The write goes through a link, so a link to no file would make the file it names.
	switch info, err := s.M.Stat(f.path()); {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case err == nil && info.Link != "" && info.Mode == 0:
		return nil, fmt.Errorf("%s is a symbolic link to a file that does not exist", f.path())
	}
	data, created, err := f.read()
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, part := range parts {
		var c []string
		if data, c, err = addMissing(data, part); err != nil {
			return nil, fmt.Errorf("%s %w", f.path(), err)
		}
		changed = append(changed, c...)
	}
	if len(changed) == 0 {
		return nil, nil
	}
	report := "add to " + f.path() + " what it lacks: "
	if created {
		report = "create " + f.path() + " with: "
	}
	return []resource.Change{writeFile{f, data, report + strings.Join(changed, ", ")}}, nil
}
