package engine

import (
	"errors"
	"reflect"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
)

// textChange is a change that says itself alone.
type textChange string

func (c textChange) String() string { return string(c) }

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

func TestLinesObserveAPlanAndWhatAStepIsBehind(t *testing.T) {
	t.Parallel()
	out := Lines{Out: &effecttest.Out{}, Prog: "ws macos secrets", Seen: map[string]bool{}}
	plan := []step.Change{textChange("would run x")}
	out.Observe(step.Event{Kind: step.Planned, Step: "ssh", Changes: plan})
	out.Observe(step.Event{Kind: step.Started, Step: "ssh", Changes: plan})
	out.Observe(step.Event{Kind: step.Planned, Step: "ssh", Check: true, Changes: plan})
	out.Observe(step.Event{Kind: step.Skipped, Step: "git", After: "ssh"})
	out.Observe(step.Event{Kind: step.Skipped, Step: "zed"})
	out.Observe(step.Event{Kind: step.Planned, Step: "ssh", Check: true, Changes: plan, LeftOut: true})
	out.Observe(step.Event{Kind: step.Skipped, Step: "git", After: "ssh", LeftOut: true})
	out.Observe(step.Event{Kind: step.Skipped, Step: "rex", Err: errors.New("no file"), LeftOut: true})
	want := []string{
		"say: ws macos secrets: would run x",
		"say: ws macos secrets: git: after ssh", "say: ws macos secrets: warning: left out: no file",
	}
	if got := out.Out.(*effecttest.Out).Lines; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}
