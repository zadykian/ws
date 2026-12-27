package setup_test

import (
	"testing"

	"github.com/zadykian/ws/internal/setup"
)

// A path counts once, whether a tree lacks it, holds it otherwise or holds it alone.
func TestLinesDifferCountsEachPathOnce(t *testing.T) {
	t.Parallel()
	want := setup.Lines{"mise.toml": setup.FileLine(0o644, []byte{1}), "ubuntu": setup.DirLine(0o755), "run": setup.LinkLine("ubuntu/run")}
	for name, c := range map[string]struct {
		have setup.Lines
		n    int
	}{
		"alike":       {setup.Lines{"mise.toml": "f 644 01", "ubuntu": "d 755", "run": "l ubuntu/run"}, 0},
		"none":        {nil, 3},
		"a mode":      {setup.Lines{"mise.toml": "f 600 01", "ubuntu": "d 755", "run": "l ubuntu/run"}, 1},
		"a body":      {setup.Lines{"mise.toml": "f 644 02", "ubuntu": "d 755", "run": "l ubuntu/run"}, 1},
		"a path more": {setup.Lines{"mise.toml": "f 644 01", "ubuntu": "d 755", "run": "l ubuntu/run", "more": "d 755"}, 1},
		"a path less": {setup.Lines{"mise.toml": "f 644 01", "run": "l elsewhere"}, 2},
	} {
		if got := want.Differ(c.have); got != c.n {
			t.Errorf("%s: Differ() = %d, want %d", name, got, c.n)
		}
	}
}
