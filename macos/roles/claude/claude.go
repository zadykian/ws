// Package claude adds to claude's user settings on the Mac the files that a guest's role adds,
// with the read-only set.
package claude

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/claudecfg"
)

// PermissionSet is the Mac's set. claude on the Mac reads, and a guest's writes and builds.
const PermissionSet = "read-only"

// Settings adds to the settings under home what they lack of PermissionSet and of the choices, and
// holds claude's two caps on agents at the Mac's logical cores. ws macos runs as the user, so the
// user writes the file.
func Settings(m effect.Machine, home string) claudecfg.UserSettings {
	return claudecfg.UserSettings{File: claudecfg.File{M: m, Home: home, Pass: m.PassInput}, Files: claudecfg.Files,
		Permissions: PermissionSet, Cores: claudecfg.Cores()}
}
