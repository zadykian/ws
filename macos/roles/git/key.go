package git

import (
	"context"
	"fmt"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

// CardKeys is the cards' keys as signing keys of the account at GitHub, each titled by its card. No
// title is one that servers remove takes for a guest's, as that holds an @ and a card's name none.
type CardKeys struct {
	M     effect.Machine
	Cards loginkeys.List
}

// Plan returns an upload for each card's key that the account lacks. A key that it holds under any
// title is in sync, as GitHub takes a key once. No other key goes: GitHub verifies a commit at its
// push, and a retired card's may not be pushed yet. It fails where GitHub gives gh no answer.
func (k CardKeys) Plan(ctx context.Context) ([]resource.Change, error) {
	held, err := ghcli.Keys(ctx, k.M)
	if err != nil {
		return nil, fmt.Errorf("cannot list the account's signing keys by gh: %w: run ws macos setup again once "+
			"GitHub answers", err)
	}
	have := map[string]bool{}
	for _, h := range held {
		have[h.Key] = true
	}
	var changes []resource.Change
	for _, c := range k.Cards {
		if key := ghcli.FirstTwo(c.Line); !have[key] {
			have[key] = true
			changes = append(changes, upload{m: k.M, title: c.Name, key: key})
		}
	}
	return changes, nil
}

// upload adds key to the account as a signing key.
type upload struct {
	m          effect.Machine
	title, key string
}

func (u upload) String() string {
	return "would add the key of the card " + u.title + " to GitHub as a signing key"
}

func (u upload) Apply(ctx context.Context) error {
	if err := ghcli.AddKey(ctx, u.m, u.title, u.key); err != nil {
		return fmt.Errorf("cannot add the key of the card %s to GitHub as a signing key by gh: %w", u.title, err)
	}
	return nil
}
