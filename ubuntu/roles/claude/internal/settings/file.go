package settings

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// file is the user's ~/.claude/settings.json on m, which each unit of the role edits in turn.
type file struct {
	m    effect.Machine
	user account.User
}

func (f file) path() string { return f.user.Home + "/.claude/settings.json" }

// read returns the file's data, and whether the file is missing, which gives no data.
func (f file) read() (data []byte, missing bool, err error) {
	data, err = f.m.ReadFile(f.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	return data, false, err
}

// writeFile writes the file whole. Its report names keys alone, never the file's other content:
// it may hold tokens.
type writeFile struct {
	f      file
	data   []byte
	report string
}

func (c writeFile) String() string { return c.report }

// Apply writes through a link, as into a clone of dotfiles. A new file gets claude's mode, and an
// existing one keeps its own. A missing ~/.claude is made at 0755.
func (c writeFile) Apply(ctx context.Context) error {
	return c.f.user.PassInput(ctx, c.f.m, c.data, "sh", "-c", `umask 022 && mkdir -p "${1%/*}" && cat >"$1"`, "sh", c.f.path())
}
