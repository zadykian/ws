package git

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

// Login is gh's login at GitHub, with ws's scopes. Terminal says that a person sits at standard
// input: gh's login waits on one, at the browser and at the terminal.
type Login struct {
	M        effect.Machine
	Terminal bool
}

// Plan returns the login where gh holds none, or the refresh of the scopes that the login lacks.
// It fails where GitHub gives gh no answer.
func (l Login) Plan(ctx context.Context) ([]resource.Change, error) {
	in, err := ghcli.ReadLogin(ctx, l.M)
	if err != nil {
		return nil, fmt.Errorf("%w: run ws macos setup again once GitHub answers", err)
	}
	if !in.In {
		return []resource.Change{logIn{l}}, nil
	}
	if lacks := in.Lacks(); len(lacks) > 0 {
		return []resource.Change{addScopes{l, lacks}}, nil
	}
	return nil, nil
}

// errNoTerminal is the failure of a login with no person to answer it, which would wait for one
// until gh's code expires.
var errNoTerminal = errors.New("gh's login asks a person at a terminal and in the browser: run ws macos setup in a terminal")

type logIn struct{ l Login }

func (logIn) String() string {
	return "would log gh in to " + ghcli.Host + " in the browser, with the scopes " + strings.Join(ghcli.Scopes, ", ")
}

func (c logIn) Apply(ctx context.Context) error {
	if !c.l.Terminal {
		return errNoTerminal
	}
	if err := ghcli.LogIn(ctx, c.l.M); err != nil {
		return fmt.Errorf("gh's login failed: %w: run ws macos setup again to log in", err)
	}
	return nil
}

type addScopes struct {
	l     Login
	lacks []string
}

func (c addScopes) String() string {
	return "would give gh's login the scopes " + strings.Join(c.lacks, ", ") + ", in the browser"
}

func (c addScopes) Apply(ctx context.Context) error {
	if !c.l.Terminal {
		return errNoTerminal
	}
	if err := ghcli.AddScopes(ctx, c.l.M); err != nil {
		return fmt.Errorf("gh's refresh of its scopes failed: %w: run ws macos setup again, or %s", err, ghcli.Refresh)
	}
	return nil
}
