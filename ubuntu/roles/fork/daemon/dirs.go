package daemon

import (
	"context"
	"encoding/json"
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
// The caller holds the fork's lock, so that two execs lose neither's directory.
func (s *Service) recordDir(ctx context.Context, name, dir string) error {
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return err
	}
	n, ok := tree.Node(name)
	if !ok {
		return errNotFound
	}
	dirs := withDir(n.State.Dirs, dir)
	if slices.Equal(dirs, n.State.Dirs) {
		return nil
	}
	text, err := json.Marshal(dirs)
	if err != nil {
		return err
	}
	if _, err := incus(ctx, s.M, editLimit, "config", "set", name, KeyDirs+"="+string(text)); err != nil {
		return err
	}
	s.reader.Invalidate()
	return nil
}
