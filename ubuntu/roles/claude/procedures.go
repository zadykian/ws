// Package claude is the claude role's procedures, which no kind holds: claude's user settings,
// telemetry, and its plugins with their marketplaces. It links claude's files into the tree's
// volume too. Commands of ws run them for the role's units. See ubuntu/roles/claude/README.md.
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

// userCLI runs claude as the user, from its native install, in the home and from a cleared env.
func userCLI(m effect.Machine, user account.User) claudecfg.CLI {
	return claudecfg.CLI{Bin: user.Home + "/.local/bin/claude", Output: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return user.Output(ctx, m, name, args...)
	}}
}

// PermissionSet is the set that a guest's claude takes, whatever its values: a guest is a
// developer's machine.
const PermissionSet = "developer"

// SettingsParts adds to claude's user settings what they lack of PermissionSet's rules, and the
// hook that records a fork's conversations. mise's merge holds the days and the caps, and adds the
// choices, before ws's units run.
func SettingsParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{
		claudecfg.UserSettings{File: userFile(m, a.User), Files: claudecfg.Files, Permissions: PermissionSet,
			Keys: RecordHook},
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

// PluginsParts installs and enables the toolkit's plugins for root, from its marketplace, and adds
// the marketplaces of WS_CLAUDE_MARKETPLACES after them.
func PluginsParts(v values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	var others claudecfg.Marketplaces
	for _, mk := range v.Claude.Marketplaces {
		others = append(others, claudecfg.Marketplace{Name: mk.Name, Source: mk.Source, Key: "WS_CLAUDE_MARKETPLACES"})
	}
	return []resource.Resource{claudecfg.Toolkit{M: m, CLI: userCLI(m, a.User), Marketplaces: others}}
}
