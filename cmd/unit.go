package cmd

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

// unitCmd returns Ubuntu's ws unit. It builds everywhere, so that the tests run anywhere: only its
// entry in the groups is built for Linux alone.
func unitCmd(p cli.Env) *cobra.Command { return ubuntucli.UnitCmd(p) }
