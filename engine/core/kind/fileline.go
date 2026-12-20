package kind

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/file"
)

// checkLine refuses a line's fields that no plan could take. The file holds its owner's text too,
// so a field that writes a whole file has no place here. A line of more than one line takes has,
// as no one line of the file equals it. An absent line is one line, which a run takes out.
func (f filePart) checkLine() error {
	switch {
	case f.Line == "":
		return errors.New("has goes with line")
	case f.Template != "" || f.Source != "" || f.Group != "" || f.Secret || f.AbsentWhenEmpty || f.RequireMark:
		return errors.New("a line takes owner, mode, line_at, check, has, absent, after and when alone")
	case f.Absent && (f.Mode != 0 || f.LineAt != "" || len(f.Check) > 0 || len(f.Has) > 0):
		return errors.New("an absent line takes owner, after and when alone")
	case f.Absent && strings.Contains(strings.TrimSuffix(f.Line, "\n"), "\n"):
		return errors.New("an absent line is one line")
	case strings.Contains(strings.TrimSuffix(f.Line, "\n"), "\n") && len(f.Has) == 0:
		return errors.New("a line of more than one line takes has")
	}
	return nil
}

// lines is the line in its owner's file. The owner may make a link, so a link at the file or on the
// way is refused. On the Mac, where ws reads as the user, a link at the file whose target holds the
// line is in sync, as a dotfiles manager links one.
func (f filePart) lines(e Env, owner account.Account, rel string) file.HomeLines {
	text := f.Line
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	mode := fs.FileMode(f.Mode)
	if mode == 0 {
		mode = 0o644
	}
	l := owner.Lines(e.M, rel, file.HomeLines{Lines: text, Shown: shown(text), Top: f.LineAt != "end", Gone: f.Absent, Mode: mode,
		Has: f.holds(e)})
	l.Check = f.checker()
	l.Follow = e.System == MacOS
	return l
}

// shown is the text on one line, as the remedy quotes it.
func shown(text string) string {
	var parts []string
	for l := range strings.Lines(text) {
		if t := strings.TrimSpace(l); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// holds says whether a file's text holds the line. A has that exits other than 0 and 1 fails the
// plan with the first line of its standard error. So a command can refuse a file whose line sits
// out of place. A has of ws's own gets the hidden names (handTo).
func (f filePart) holds(e Env) func(context.Context, effect.Machine, string, []byte) (bool, error) {
	if len(f.Has) == 0 {
		want := strings.TrimSpace(f.Line)
		return func(_ context.Context, _ effect.Machine, _ string, text []byte) (bool, error) {
			for l := range strings.Lines(string(text)) {
				if strings.TrimSpace(l) == want {
					return true, nil
				}
			}
			return false, nil
		}
	}
	return func(ctx context.Context, m effect.Machine, path string, text []byte) (bool, error) {
		_, err := handTo(m, e.Self, e.Hidden, f.Has[0]).RunInput(ctx, text, f.Has[0], f.Has[1:]...)
		var exit *exec.ExitError
		switch {
		case err == nil:
			return true, nil
		case !errors.As(err, &exit):
			return false, fmt.Errorf("has of %s: %w", path, err)
		case exit.ExitCode() == 1:
			return false, nil
		}
		why, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		return false, fmt.Errorf("%s refuses %s, exit status %d: %s", f.Has[0], path, exit.ExitCode(), why)
	}
}
