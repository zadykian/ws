package cli

import (
	"runtime/debug"

	"github.com/spf13/cobra"
)

func versionOf(tag string, info *debug.BuildInfo, ok bool) string {
	if tag != "" {
		return tag
	}
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}

// Version returns ws version.
func Version(p Env) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the version of this ws",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			_, err := c.OutOrStdout().Write([]byte(p.Version + "\n"))
			return err
		},
	}
}
