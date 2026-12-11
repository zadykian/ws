// Command vale-help runs Vale on the help of each ws command, as Linux and the Mac each build it.
// It reads the tree at run time, as a read of the source would miss the help built there:
//
//	go run ./.tools/vale-help
//
// It checks each command's short help, long help and flags' usage with .tools/lint/vale.ini. It
// prints each alert as COMMAND, FIELD:LINE:COL CHECK MESSAGE, its line counted in the field. It
// exits with 1 where it prints one, and with 2 where it fails, though go run exits with 1 for
// both. Run it from the repository's root.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/cmd"
	"github.com/zadykian/ws/engine/cli/clitest"
)

func main() {
	os.Exit(run(cmd.Roots(clitest.Env()), os.Stdout, os.Stderr))
}

func run(roots []*cobra.Command, stdout, stderr io.Writer) int {
	found, err := check(texts(roots), stderr)
	for _, f := range found {
		_, _ = fmt.Fprintf(stdout, "%s, %s:%d:%d %s %s\n", f.command, f.field, f.line, f.col, f.check, f.message)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vale-help: %v\n", err)
		return 2
	}
	return min(len(found), 1)
}
