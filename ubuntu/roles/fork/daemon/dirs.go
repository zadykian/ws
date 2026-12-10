package daemon

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
)

// The bounds of a fork's record of directories: incus config set takes the record as one argument,
// which Linux caps at 128 KiB.
const (
	maxDirs     = 64
	maxDirsText = 64 << 10
)

// withDir returns dirs with a new dir added at the end. Past the bounds, the oldest after the first
// goes, as the first is the one the fork was made for.
func withDir(dirs []string, dir string) []string {
	if dir == "" || slices.Contains(dirs, dir) {
		return dirs
	}
	out := append(slices.Clone(dirs), dir)
	for len(out) > 1 && (len(out) > maxDirs || dirsText(out) > maxDirsText) {
		out = slices.Delete(out, 1, 2)
	}
	return out
}

// dirsText is the length of the record's JSON.
func dirsText(dirs []string) int {
	text, _ := json.Marshal(dirs)
	return len(text)
}

// recordDir adds dir to the fork's record, which the guard of its removal reads for repositories.
// It notes whether dir sits in one before a command can move it. The caller holds the fork's lock,
// so that two execs lose neither's directory.
func (s *Service) recordDir(ctx context.Context, name, dir string) error {
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return err
	}
	n, ok := tree.Node(name)
	if !ok {
		return errNotFound
	}
	if dir == "" {
		return nil
	}
	dirs := withDir(n.State.Dirs, dir)
	inRepo := map[string]bool{}
	for _, d := range dirs {
		if in, noted := n.State.InRepo[d]; noted {
			inRepo[d] = in
		}
	}
	if _, noted := inRepo[dir]; !noted {
		// A dir that is gone, or that git cannot read, stays unnoted, and the guard reads it as one
		// that sat in a repository.
		exit, _, err := s.git(ctx, name, dir, "rev-parse", "--show-toplevel")
		if err == nil {
			inRepo[dir] = exit == 0
		}
	}
	if slices.Equal(dirs, n.State.Dirs) && maps.Equal(inRepo, n.State.InRepo) {
		return nil
	}
	dirsText, err := json.Marshal(dirs)
	if err != nil {
		return err
	}
	inText, err := json.Marshal(inRepo)
	if err != nil {
		return err
	}
	_, err = incus(ctx, s.M, editLimit, "config", "set", name, KeyDirs+"="+string(dirsText), KeyInRepo+"="+string(inText))
	return err
}
