package claude

import (
	"context"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
)

// Bin is claude's command, which the cask claude-code links into Homebrew's bin.
const Bin = "/opt/homebrew/bin/claude"

// Plugins installs and enables the toolkit's plugins for the home's user, as a guest's role does
// for root. ws macos runs as the user, so claude runs as the user too. Without claude it plans
// nothing: the apps' run installs it after the run of ws's units, then runs them again.
func Plugins(m effect.Machine, home string) resource.Resource {
	cli := claudecfg.CLI{Bin: Bin, Output: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		// A project's settings count where claude runs, so it runs in the home, as on a guest.
		return m.Run(ctx, "sh", append([]string{"-c", `cd "$1" && shift && exec "$@"`, "sh", home, name}, args...)...)
	}}
	return claudecfg.Toolkit{M: m, CLI: cli, NeedsClaude: true}
}
