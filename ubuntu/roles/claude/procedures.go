// Package claude is the claude role's procedures, which no kind holds: claude's user settings,
// telemetry and plugin marketplaces. Commands of ws run them for the role's units. See ubuntu/roles/claude/README.md.
package claude

import (
	"embed"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/roles/claude/internal/settings"
	"github.com/zadykian/ws/ubuntu/values"
)

// A Procedure is a procedure of the role's that no kind holds. It gives the parts that a command of
// ws settles for a unit, from the values and root's account.
type Procedure func(v values.Values, a account.Account, m effect.Machine, u effect.Units, out effect.Out) []resource.Resource

// settingsFiles are the permission sets, a file each, and the choices, which SettingsParts adds.
//
//go:embed files/settings
var settingsFiles embed.FS

// PermissionSet is the set that a guest's claude takes, whatever its values: a guest is a
// developer's machine.
const PermissionSet = "developer"

// SettingsParts adds to claude's user settings what they lack of PermissionSet and of the role's
// choices.
func SettingsParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{
		settings.UserSettings{M: m, User: a.User, Files: settingsFiles, Permissions: PermissionSet},
	}
}

// KeepDays is how long claude keeps a session's transcript, as its cleanupPeriodDays, and the
// history timer its recall. A prompt typed or pasted there may hold a token.
const KeepDays = 90

// TelemetryParts sets claude's telemetry keys in its user settings, and cleanupPeriodDays. The
// user's own write makes ~/.claude where claude's installer has not. An existing one keeps its
// mode: it holds claude's credentials.
func TelemetryParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{settings.Telemetry{M: m, User: a.User, Env: v.Claude.TelemetryEnv, CleanupPeriodDays: KeepDays}}
}

// MarketplacesParts adds the plugin marketplaces of WS_CLAUDE_MARKETPLACES. An empty list asks
// claude nothing, as its unit exists on every machine.
func MarketplacesParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	if len(v.Claude.Marketplaces) == 0 {
		return nil
	}
	return []resource.Resource{Marketplaces{M: m, User: a.User, List: v.Claude.Marketplaces}}
}
