package claude

import (
	"context"
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
)

// Bin is claude's command, which the cask claude-code links into Homebrew's bin.
const Bin = "/opt/homebrew/bin/claude"

// Plugins installs and enables the toolkit's plugins for the home's user, as a guest's role does
// for root. ws macos runs as the user, so claude runs as the user too.
func Plugins(m effect.Machine, home string) resource.Resource {
	cli := claudecfg.CLI{Bin: Bin, Output: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		// A project's settings count where claude runs, so it runs in the home, as on a guest.
		return m.Run(ctx, "sh", append([]string{"-c", `cd "$1" && shift && exec "$@"`, "sh", home, name}, args...)...)
	}}
	return plugins{m, claudecfg.Toolkit{M: m, CLI: cli}}
}

type plugins struct {
	m       effect.Machine
	toolkit claudecfg.Toolkit
}

// Plan plans nothing without claude. The apps' run installs it after the run of ws's units, and
// runs the units again after its casks, so this unit then sets the plugins up.
func (p plugins) Plan(ctx context.Context) ([]resource.Change, error) {
	if _, err := p.m.Stat(Bin); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return p.toolkit.Plan(ctx)
}
