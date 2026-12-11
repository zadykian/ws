package values

import (
	"fmt"
	"strings"
)

// check refuses an interface's name that the role's netplan file could not hold. The file quotes it
// in YAML's double quotes, so a byte that would need an escape there, or that JSON escapes, fails.
func (c Cable) check() error {
	if c.Interface == "" {
		return nil
	}
	if strings.ContainsFunc(c.Interface, func(r rune) bool {
		return r <= ' ' || r == 0x7f || strings.ContainsRune("/\"\\<>&", r)
	}) {
		return fmt.Errorf("WS_CABLE_INTERFACE %q is not an interface's name", c.Interface)
	}
	return nil
}
