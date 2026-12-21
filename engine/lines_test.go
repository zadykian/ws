package engine

import (
	"reflect"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestLinesPrefixLines(t *testing.T) {
	t.Parallel()
	out := Lines{Out: &effecttest.Out{}, Prog: "ws macos secrets", Seen: map[string]bool{}}
	out.Say("wrote %s", "f")
	out.Say("%s: %s", "Answers", "bad")
	out.Warn("w %d", 1)
	out.Warn("w %d", 1)
	want := []string{
		"say: ws macos secrets: wrote f", "say: ws macos secrets: Answers: bad", "say: ws macos secrets: warning: w 1",
	}
	if got := out.Out.(*effecttest.Out).Lines; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}
