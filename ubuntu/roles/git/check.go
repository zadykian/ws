// Package git holds the git role's procedures, which ws ubuntu guest git runs for the role's
// units. See ubuntu/roles/git/README.md.
package git

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/values"
)

// Check refuses what the role's units would act on: a clone that checkClones refuses, and a servers
// file that readRoutes refuses. It returns the notes of what in the account's files shadows
// ws's settings, which name settings and sections, never a value.
func Check(ctx context.Context, m effect.Machine, a account.Account, v values.Values) ([]string, error) {
	if err := checkClones(v.Git.Clones); err != nil {
		return nil, err
	}
	if _, err := readRoutes(m); err != nil {
		return nil, err
	}
	text, err := a.ReadHome(m, ".gitconfig")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	// A misplaced include is the include unit's to refuse: the notes leave it out.
	holds, err := Included(ctx, m, "~/.gitconfig", text)
	var out misplaced
	if err != nil && !errors.As(err, &out) {
		return nil, err
	}
	return shadow{M: m, A: a}.notes(ctx, text, err == nil && !holds)
}
