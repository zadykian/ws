// Command ws sets up the server and the Mac that works on it.
package main

import (
	"os"

	"github.com/zadykian/ws/cmd"
)

func main() { os.Exit(cmd.Execute()) }
