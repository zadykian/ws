// Package claude adds to claude's user settings on the Mac the files that a guest's role adds,
// with the readonly set.
package claude

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/claudecfg"
)

// PermissionSet is the Mac's set. It lets claude's reads run with no check, and a guest's set its
// writes and builds too. In auto mode claude's own check decides the rest.
const PermissionSet = "readonly"

// Settings adds to the settings under home what they lack of PermissionSet's rules. mise's merge
// takes the rest, as on a guest. ws macos runs as the user, so the user writes the file.
func Settings(m effect.Machine, home string) claudecfg.UserSettings {
	return claudecfg.UserSettings{File: claudecfg.File{M: m, Home: home, Pass: m.PassInput}, Files: claudecfg.Files,
		Permissions: PermissionSet}
}
