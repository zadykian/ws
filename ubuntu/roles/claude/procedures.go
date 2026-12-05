// Package claude is the claude role's procedures, which no kind holds: claude's user settings,
// telemetry, plugin marketplaces and the toolkit's plugins. Commands of ws run them for the role's units. See ubuntu/roles/claude/README.md.
package claude

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/roles/claude/internal/settings"
	"github.com/zadykian/ws/ubuntu/values"
)

// A Procedure is a procedure of the role's that no kind holds. It gives the parts that a command of
// ws settles for a unit, from the values and root's account.
type Procedure func(v values.Values, a account.Account, m effect.Machine, u effect.Units, out effect.Out) []resource.Resource

// PermissionSet is the set that a guest's claude takes, whatever its values: a guest is a
// developer's machine.
const PermissionSet = "developer"

// SettingsParts adds to claude's user settings what they lack of PermissionSet and of the
// choices, and holds cleanupPeriodDays at claudecfg.KeepDays. It holds claude's two caps on agents
// at the cores that the guest's limits.cpu leaves it.
func SettingsParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{
		claudecfg.UserSettings{File: settings.UserFile(m, a.User), Files: claudecfg.Files, Permissions: PermissionSet,
			Cores: claudecfg.Cores()},
	}
}

// TelemetryParts sets claude's telemetry keys in its user settings. The user's own write makes
// ~/.claude where claude's installer has not. An existing one keeps its mode: it holds claude's
// credentials.
func TelemetryParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{settings.Telemetry{M: m, User: a.User, Env: v.Claude.TelemetryEnv}}
}

// PluginsParts installs and enables the toolkit's plugins for root, from its marketplace.
func PluginsParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{claudecfg.Toolkit{M: m, CLI: userCLI(m, a.User)}}
}

// MarketplacesParts adds the plugin marketplaces of WS_CLAUDE_MARKETPLACES. An empty list asks
// claude nothing, as its unit exists on every machine.
func MarketplacesParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	if len(v.Claude.Marketplaces) == 0 {
		return nil
	}
	return []resource.Resource{Marketplaces{M: m, User: a.User, List: v.Claude.Marketplaces}}
}
