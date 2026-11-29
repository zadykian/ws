package local

import (
	"os"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Hand returns the machine whose commands keep the named variables of Hidden. A kind hands them to
// a command of ws's own, which reads the run's inputs from them. Every other command goes without.
func (m OSMachine) Hand(names []string) effect.Machine {
	m.handed = slices.Clone(names)
	return m
}

// unhidden returns env less each entry whose name the machine hides and has not handed.
func (m OSMachine) unhidden(env []string) []string {
	return slices.DeleteFunc(env, func(e string) bool {
		name, _, _ := strings.Cut(e, "=")
		return slices.Contains(m.Hidden, name) && !slices.Contains(m.handed, name)
	})
}

// execEnv is the env of the program that Exec starts: ws's own less the hidden names, with set's
// entries set.
func (m OSMachine) execEnv(set []string) []string {
	return withEnv(m.unhidden(os.Environ()), set)
}
