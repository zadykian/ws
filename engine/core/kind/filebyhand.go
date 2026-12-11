package kind

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/file"
)

// fileByHand is a file's fields for a file that its owner edits by hand too, as a user's own
// config is.
type fileByHand struct {
	// LineAt puts Line at the file's "top", with a blank line after it, where unset. "end" puts it
	// last, for a format whose last setting wins or that reads an include where it sits. It goes
	// with line.
	LineAt string `toml:"line_at"`
	// CommentSign is the comment sign before ws's mark, for require_mark: "#" where unset, "//"
	// for JSON with comments. It takes no white space.
	CommentSign string `toml:"comment_sign"`
	// KeepForeign leaves a file that lacks the mark, with a warning, where require_mark would fail
	// the plan: the user may keep a file of their own there. Once the user removes it, the next run
	// writes ws's. It goes with require_mark, as does comment_sign.
	KeepForeign bool `toml:"keep_foreign"`
	// Seed writes the file where nothing is at its path, a link included, and never reads it
	// after. Its owner's tool writes it from then on, as Zed writes its settings.json from its UI.
	// It takes no line, absent, absent_when_empty, backup, require_mark or check.
	Seed bool `toml:"seed"`
}

// checkByHand refuses the fields of fileByHand that no plan could take.
func (f filePart) checkByHand() error {
	switch {
	case f.LineAt != "" && f.Line == "":
		return errors.New("line_at goes with line")
	case f.LineAt != "" && f.LineAt != "top" && f.LineAt != "end":
		return fmt.Errorf("line_at %q is top or end", f.LineAt)
	case (f.CommentSign != "" || f.KeepForeign) && !f.RequireMark:
		return errors.New("comment_sign and keep_foreign go with require_mark")
	case f.CommentSign != "" && strings.ContainsAny(f.CommentSign, " \t\r\n"):
		return fmt.Errorf("comment_sign %q takes no white space", f.CommentSign)
	case f.Seed && (f.Line != "" || f.Absent || f.AbsentWhenEmpty || f.Backup || f.RequireMark || len(f.Check) > 0):
		return errors.New("seed takes a file that ws writes once: no line, absent, absent_when_empty, backup, require_mark or check")
	}
	return nil
}

// guarded returns the file's resource behind its guards.
func (f filePart) guarded(e Env, owner account.Account, r resource.Resource) resource.Resource {
	switch {
	case f.Seed:
		return seed{m: e.M, path: f.Path, file: r}
	case !f.RequireMark:
		return r
	}
	return requireMark{m: e.M, out: e.Out, path: f.Path, mark: cmp.Or(f.CommentSign, "#") + " " + file.Mark,
		home: owner.User, keep: f.KeepForeign, file: r}
}

// seed plans file where nothing is at path, a link included, and nothing where anything is.
type seed struct {
	m    effect.Machine
	path string
	file resource.Resource
}

func (s seed) Plan(ctx context.Context) ([]resource.Change, error) {
	_, err := s.m.Stat(s.path)
	switch {
	case err == nil:
		return nil, nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return s.file.Plan(ctx)
}
