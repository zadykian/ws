//go:build linux

package cmd

import (
	"github.com/spf13/cobra"
	"os"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/local"
	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

// groups returns the command groups that exist on this system: ws ubuntu, ws unit and ws update, on
// Linux. ws update ends in the setup of the machine's side, and runs as root.
// It runs as root, which ws unit write checks, so the machine's root commands go without sudo: a
// container has none.
func groups(p cli.Env) []*cobra.Command {
	p.Machine = serverMachine()
	return []*cobra.Command{ubuntuCmd(p), unitCmd(p), cli.Update(p, true, ubuntucli.UpdateSetups())}
}

// serverMachine runs root's commands bare, and drops the secret inputs from every command's env: a
// kind hands them to a command of ws's own alone. Where ws is root, it reads root's files in
// process, with no fork of sh or cat.
func serverMachine() local.OSMachine {
	return local.OSMachine{Sudo: []string{}, Hidden: ubuntucli.SecretInputs(), UserReads: os.Geteuid() == 0}
}
