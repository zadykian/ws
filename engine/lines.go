package engine

import (
	"fmt"

	"github.com/zadykian/ws/engine/core/effect"
)

// Lines prefixes a line with the path of the command that prints it, and says each warning once,
// as a step plans again after it applies.
type Lines struct {
	effect.Out
	// Prog is the prefix: the command's path.
	Prog string
	// Seen holds the warnings said.
	Seen map[string]bool
}

// Say prints the line after the prefix.
func (o Lines) Say(format string, a ...any) {
	o.Out.Say("%s: "+format, append([]any{o.Prog}, a...)...)
}

// Warn says a warning once.
func (o Lines) Warn(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	if !o.Seen[line] {
		o.Seen[line] = true
		o.Out.Say("%s: warning: %s", o.Prog, line)
	}
}
