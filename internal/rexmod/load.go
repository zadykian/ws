// Package rexmod is what both sides know of ws's Lua module for Rex, ws.lua. It holds the line that
// loads the module, and where a user's init.lua holds that line.
package rexmod

import (
	"fmt"
	"strings"
)

// Line loads the module. It goes at the top of the user's init.lua, so that their binds below it win.
const Line = `dofile("/etc/ws/rex.lua")`

// Loaded says whether the text of init.lua loads the module before any line of the user's. True
// means Line comes first, blank lines and comments aside, and false that no line is Line. It fails
// where Line sits below a line of the user's, or comes twice, as ws's binds would then win.
func Loaded(text string) (bool, error) {
	at, users := 0, false
	for n, line := range strings.Split(text, "\n") {
		switch line = strings.TrimSpace(line); {
		case line == "" || strings.HasPrefix(line, "--"):
		case line != Line:
			users = true
		case at > 0:
			return false, fmt.Errorf("lines %d and %d of init.lua both load %s: remove line %d", at, n+1, Line, n+1)
		case users:
			return false, fmt.Errorf("line %d of init.lua loads ws's module below your own lines, "+
				"whose binds it would override: move it to the top", n+1)
		default:
			at = n + 1
		}
	}
	return at > 0, nil
}
