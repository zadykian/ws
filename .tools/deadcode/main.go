// Command deadcode prints each function that no program of ws reaches, as nothing calls it or tests
// alone do. make deadcode runs it. The patterns must hold every program of ws, those of .tools too,
// as it prints a function that only a missing one calls.
//
// It exits with 1 where it prints one, and with 2 where it fails, though go run exits with 1 for
// both. .tools/README.md says what it cannot see.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	tool, err := toolPath(os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "deadcode:", err)
		os.Exit(2)
	}
	os.Exit(report(tool, os.Args[1:], os.Stdout, os.Stderr))
}

// report prints the functions of the patterns' packages that no program reaches, and returns the
// exit code. deadcode itself exits with 0 where it finds one.
func report(tool string, patterns []string, stdout, stderr io.Writer) int {
	found, err := unreached(tool, patterns, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "deadcode: %v\n", err)
		return 2
	}
	for _, f := range found {
		_, _ = fmt.Fprintf(stdout, "%s:%d:%d: no program reaches %s\n", f.Position.File, f.Position.Line, f.Position.Col, f.Name)
	}
	return min(len(found), 1)
}
