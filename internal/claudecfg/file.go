package claudecfg

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"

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

// Read returns the file's data, and whether the file is missing, which gives no data. It refuses a
// link to no file, as a write through it would make the file it names.
func (f File) Read() (data []byte, missing bool, err error) {
	switch info, err := f.M.Stat(f.Path()); {
	case errors.Is(err, fs.ErrNotExist):
		return nil, true, nil
	case err != nil:
		return nil, false, err
	case info.Link != "" && info.Mode == 0:
		return nil, false, fmt.Errorf("%s is a symbolic link to a file that does not exist", f.Path())
	}
	data, err = f.M.ReadFile(f.Path())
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
	cmd := WriteCommand(c.F.Path(), len(c.Data))
	return c.F.Pass(ctx, c.Data, cmd[0], cmd[1:]...)
}

// writeScript writes its stdin to a temp file beside the file that $1 names, then moves it over
// where it took all $2 bytes. So a write cut short, or an input that ends early, leaves the old
// file whole. It takes no flag of GNU's alone: the Mac runs it.
const writeScript = `umask 022
f=$1 n=0
while [ -L "$f" ]; do
  n=$((n + 1))
  [ "$n" -le 40 ] || { echo "$1: too many links" >&2; exit 1; }
  l=$(readlink "$f") || exit 1
  case $l in /*) f=$l ;; *) f=${f%/*}/$l ;; esac
done
mkdir -p "${f%/*}" && t=$(mktemp "$f.XXXXXX") || exit 1
trap 'rm -f "$t"' EXIT
trap 'exit 1' HUP INT TERM
if [ -e "$f" ]; then cp -p "$f" "$t"; else chmod 644 "$t"; fi && cat >"$t" || exit 1
[ $(wc -c <"$t") -eq "$2" ] || { echo "$1: the input ended before its $2 bytes" >&2; exit 1; }
mv -f "$t" "$f"`

// WriteCommand is the command that WriteFile runs, with the data of size bytes on its stdin, to
// write path.
func WriteCommand(path string, size int) []string {
	return []string{"sh", "-c", writeScript, "sh", path, strconv.Itoa(size)}
}
