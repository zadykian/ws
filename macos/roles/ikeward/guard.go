package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/roles/tunnel/plan"
)

// Reading is the guard's reading of the tunnel daemon of the server that holds ikeward's keys:
// whether on may go on, and why. Tier is the path that may answer, and empty where none does.
type Reading struct {
	Passes bool
	Why    string
	Tier   string
}

// Guard reads the tunnel daemon of name, the server whose secrets hold the profile. That server
// holds the profile's certificate too, so while it may answer, the two take turns on one address.
// A daemon's tier outlives a server that went down by about 45 s, and the guard refuses that long.
func Guard(ctx context.Context, m effect.Machine, name string) (Reading, error) {
	d := tunnel.For(name)
	if !tunnel.Loaded(ctx, m, d.Label) {
		return Reading{Passes: true, Why: "no tunnel daemon of " + name + " is loaded"}, nil
	}
	text, err := m.ReadFile(d.State)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Reading{}, fmt.Errorf("cannot read the state of %s's tunnel daemon: %w", name, err)
	}
	s, err := plan.ParseState(string(text))
	if err != nil {
		return Reading{}, fmt.Errorf("%s: %w", d.State, err)
	}
	switch s.Tier {
	case plan.TierNone:
		return Reading{Passes: true, Why: "the tunnel daemon of " + name + " finds no path to it"}, nil
	case "":
		return Reading{Why: "the tunnel daemon of " + name + " shows no tier yet, as its first round is " +
			"under way: wait, or pass --force"}, nil
	}
	return Reading{Tier: string(s.Tier), Why: fmt.Sprintf("%s may answer by its %s path, and it holds the same "+
		"certificate as ikeward's profile, so the two would take turns on one address: wait until ws macos "+
		"tunnel status shows tier none, about 45 s after %s goes down, or pass --force", name, s.Tier, name)}, nil
}
