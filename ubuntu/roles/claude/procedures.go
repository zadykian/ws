// Package claude holds the claude role's procedures, which no kind holds, for the commands that
// the role's units run. See ubuntu/roles/claude/README.md.
package claude

import (
	"context"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/values"
)

// A Procedure is a procedure of the role's that no kind holds. It gives the parts that a command of
// ws settles for a unit, from the values and root's account.
type Procedure func(v values.Values, a account.Account, m effect.Machine, u effect.Units, out effect.Out) []resource.Resource

// userFile is the user's settings file, written through the user's account, which runs a command
// as root alone.
func userFile(m effect.Machine, u account.User) claudecfg.File {
	return claudecfg.File{M: m, Home: u.Home, Pass: func(ctx context.Context, stdin []byte, name string, args ...string) error {
		return u.PassInput(ctx, m, stdin, name, args...)
	}}
}

// PermissionSet is the set that a guest's claude takes, whatever its values: a guest is a
// developer's machine.
const PermissionSet = "developer"

// SettingsParts adds to claude's user settings what they lack of PermissionSet's rules, the hook that
// records a fork's conversations, and the marketplaces of WS_CLAUDE_MARKETPLACES. mise's merge holds
// the days and the caps, and adds the choices, before ws's units run.
func SettingsParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{
		claudecfg.UserSettings{File: userFile(m, a.User), Files: claudecfg.Files, Permissions: PermissionSet,
			Keys: RecordHook, Marketplaces: v.Claude.Marketplaces},
	}
}

// TelemetryParts sets claude's telemetry keys in its user settings. The user's own write makes
// ~/.claude where claude's installer has not. An existing one keeps its mode: it holds claude's
// credentials.
func TelemetryParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{Telemetry{M: m, User: a.User, Env: v.Claude.TelemetryEnv}}
}

// SharedParts links claude's transcripts, memory and login into the volume of the guest's tree.
func SharedParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{Shared{M: m, Account: a}}
}
