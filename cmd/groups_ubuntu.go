//go:build linux

package cmd

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/local"
	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

// groups returns Linux's command groups. ws runs as root there, which ws unit write checks, so
// the machine's root commands go without sudo: a container has none.
func groups(p cli.Env) []*cobra.Command {
	p.Machine = serverMachine()
	return ubuntuGroups(p)
}

// serverMachine runs root's commands bare, and drops the secret inputs from every command's env: a
// kind hands them to a command of ws's own alone. A command that refuses no user may meet a root
// path that the user may not read, and then says to run it as root.
func serverMachine() local.OSMachine {
	return local.OSMachine{Sudo: []string{}, Hidden: ubuntucli.SecretInputs(), ReadAdvice: "run it as root"}
}
