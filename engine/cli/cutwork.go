package cli

import "github.com/spf13/cobra"

// CutWorkFlag is the flag by which a command that brings a new ws goes ahead while work runs.
const CutWorkFlag = "cut-work"

// CutWork gives c the flag.
func CutWork(c *cobra.Command) *bool {
	return c.Flags().Bool(CutWorkFlag, false, "bring a new ws while work runs, which it may cut")
}
