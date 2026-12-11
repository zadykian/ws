package cmd

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	macoscli "github.com/zadykian/ws/macos/cli"
	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

// macosCmd returns ws macos. It builds everywhere, so that the tests run on Linux: only its entry
// in the groups is built for darwin alone.
func macosCmd(p cli.Env) *cobra.Command { return macoscli.Command(p) }

// ubuntuCmd returns ws ubuntu. It builds everywhere, so that the tests run anywhere: only its
// entry in the groups is built for Linux alone.
func ubuntuCmd(p cli.Env) *cobra.Command { return ubuntucli.Command(p) }

// ubuntuGroups returns Linux's command groups.
func ubuntuGroups(p cli.Env) []*cobra.Command {
	return []*cobra.Command{ubuntuCmd(p), unitCmd(p), cli.Update(p, true, ubuntucli.UpdateSetups())}
}

// macosGroups returns the Mac's command groups.
func macosGroups(p cli.Env) []*cobra.Command {
	return []*cobra.Command{macosCmd(p), macoscli.UnitCmd(p), cli.Update(p, false, cli.FixedSetup("macos", "setup"))}
}

// Roots returns ws's root as Linux builds it and as the Mac does, on any system, so that a check
// reads the help of every command.
func Roots(p cli.Env) []*cobra.Command {
	return []*cobra.Command{cli.Root(p, ubuntuGroups(p)...), cli.Root(p, macosGroups(p)...)}
}
