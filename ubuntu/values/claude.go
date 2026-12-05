package values

import (
	"fmt"
	"slices"
)

// claudePermissionSets are the sets that the claude role holds, a file each in its
// files/settings/permissions.
var claudePermissionSets = []string{"read-only", "developer", "none"}

// check refuses a permission set that the role does not hold, so that the load fails before any
// unit runs.
func (c Claude) check() error {
	if slices.Contains(claudePermissionSets, c.Permissions) {
		return nil
	}
	return fmt.Errorf("WS_CLAUDE_PERMISSIONS is %q: it takes read-only, developer or none", c.Permissions)
}
