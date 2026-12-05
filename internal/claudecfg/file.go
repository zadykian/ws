package claudecfg

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// File is the user's ~/.claude/settings.json on M, which each unit of the role edits in turn.
type File struct {
	M    effect.Machine
	User account.User
}

// Path is the file's path.
func (f File) Path() string { return f.User.Home + "/.claude/settings.json" }

// Read returns the file's data, and whether the file is missing, which gives no data.
func (f File) Read() (data []byte, missing bool, err error) {
	data, err = f.M.ReadFile(f.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	return data, false, err
}

// WriteFile writes the file whole. Its report names keys alone, never the file's other content:
// it may hold tokens.
type WriteFile struct {
	F      File
	Data   []byte
	Report string
}

func (c WriteFile) String() string { return c.Report }

// Apply writes through a link, as into a clone of dotfiles. A new file gets claude's mode, and an
// existing one keeps its own. A missing ~/.claude is made at 0755.
func (c WriteFile) Apply(ctx context.Context) error {
	return c.F.User.PassInput(ctx, c.F.M, c.Data, "sh", "-c", `umask 022 && mkdir -p "${1%/*}" && cat >"$1"`, "sh", c.F.Path())
}
