package values

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Semaphores is the host's WS_SEMAPHORES: each name's count of slots, which the fork service holds
// for every guest and fork of the host (roles/fork). A command takes a slot by ws ubuntu guest sem
// run.
type Semaphores map[string]int

// semaphoreName is a semaphore's name: up to 32 lower-case letters, digits and dashes, a letter
// first.
var semaphoreName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// maxSlots bounds a count. A count of 0 would hold its name shut forever.
const maxSlots = 1024

// check refuses a name that a command line could not take whole, and a count past its bounds.
func (s Semaphores) check() error {
	names := slices.Sorted(maps.Keys(s))
	if at := slices.IndexFunc(names, func(n string) bool { return !semaphoreName.MatchString(n) }); at >= 0 {
		return fmt.Errorf("WS_SEMAPHORES names %q: a name is up to 32 lower-case letters, digits and dashes, a letter first", names[at])
	}
	for _, name := range names {
		if n := s[name]; n < 1 || n > maxSlots {
			return fmt.Errorf("WS_SEMAPHORES %s is %d: a count takes 1 up to %d", name, n, maxSlots)
		}
	}
	return nil
}
