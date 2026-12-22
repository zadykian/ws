package file

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

// Line is one line of a file that may hold others. A missing file is made with the owner and mode.
type Line struct {
	M    effect.Machine
	Path string
	Text string
	// Match is a regular expression for the line Text replaces. Without it, or where no line
	// matches, Text is appended unless a line is Text already.
	Match string
	// Absent removes each line that is Text or matches Match instead. It keeps the mode and owner of
	// the file the content came from, and leaves Mode, UID and GID unused. Where a line goes, a file
	// replaces a link, whose target stays. A missing file stays missing.
	Absent bool
	Mode   fs.FileMode
	// UID and GID are the owner, root's by default.
	UID, GID int
}

// Plan edits the file's lines and plans the file as File does.
func (l Line) Plan(ctx context.Context) ([]resource.Change, error) {
	re, err := regexp.Compile(l.Match)
	if err != nil {
		return nil, err
	}
	before, err := l.M.ReadRootFile(l.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	f := File{M: l.M, Path: l.Path, Content: l.edit(re, before), Mode: l.Mode, UID: l.UID, GID: l.GID,
		edit: func(now []byte) []byte { return l.edit(re, now) }}
	if l.Absent {
		// With no line to remove, File would hold a link's own mode, 0777, against its target's.
		if bytes.Equal(f.Content, before) {
			return nil, nil
		}
		info, err := l.source()
		if err != nil {
			return nil, err
		}
		f.Mode, f.UID, f.GID = info.Mode.Perm(), info.UID, info.GID
	}
	return f.Plan(ctx)
}

// source describes the file that the content came from: a link's target, or else the path itself.
func (l Line) source() (effect.Info, error) {
	info, err := l.M.Stat(l.Path)
	// Stat gives no Mode for a target it cannot stat either, so a link's mode of 0 is never taken.
	if err == nil && info.Link != "" && info.Mode == 0 {
		err = fmt.Errorf("%s is a link to %s, whose mode is 0: give that file a mode, or replace the link with the file itself",
			l.Path, info.Link)
	}
	return info, err
}

func (l Line) matches(re *regexp.Regexp, line string) bool {
	return strings.TrimSuffix(line, "\n") == l.Text || (l.Match != "" && re.MatchString(line))
}

// edit returns the file's content with the line replaced or appended.
func (l Line) edit(re *regexp.Regexp, before []byte) []byte {
	lines := strings.SplitAfter(string(before), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if l.Absent {
		return []byte(strings.Join(slices.DeleteFunc(lines, func(line string) bool { return l.matches(re, line) }), ""))
	}
	at := -1
	for i, line := range lines {
		if l.matches(re, line) {
			at = i
			break
		}
	}
	if at >= 0 {
		lines[at] = l.Text + "\n"
	} else {
		if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
			lines[n-1] += "\n"
		}
		lines = append(lines, l.Text+"\n")
	}
	return []byte(strings.Join(lines, ""))
}
