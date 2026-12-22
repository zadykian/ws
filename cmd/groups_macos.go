//go:build darwin

package cmd

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
)

// groups returns the Mac's command groups. ws update runs as the user, who asks sudo for the
// write.
func groups(p cli.Env) []*cobra.Command {
	p.Machine = macosMachine()
	return macosGroups(p)
}
