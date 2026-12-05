package claudecfg

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
)

// File is a user's ~/.claude/settings.json on M, which each unit of claude's edits in turn.
type File struct {
	M    effect.Machine
	Home string
	// Pass runs a command as the file's owner, with stdin. Where ws runs as root, it goes through
	// the owner's account. Where ws runs as the owner, the machine's own PassInput runs it.
	Pass func(ctx context.Context, stdin []byte, name string, args ...string) error
}

// Path is the file's path.
func (f File) Path() string { return f.Home + "/.claude/settings.json" }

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
	cmd := WriteCommand(c.F.Path())
	return c.F.Pass(ctx, c.Data, cmd[0], cmd[1:]...)
}

// writeScript writes its stdin to the file $1 names.
const writeScript = `umask 022 && mkdir -p "${1%/*}" && cat >"$1"`

// WriteCommand is the command that WriteFile runs, with the data on its stdin, to write path.
func WriteCommand(path string) []string { return []string{"sh", "-c", writeScript, "sh", path} }
