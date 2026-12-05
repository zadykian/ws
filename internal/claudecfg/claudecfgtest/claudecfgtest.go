// Package claudecfgtest holds what the tests of claude's settings share: the stand-in for the write
// of ~/.claude/settings.json, so that the write's command is spelled in claudecfg alone.
package claudecfgtest

import (
	"strings"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg"
)

// ExpectWrite lets m take the write of the settings file at path. prefix starts the command where
// ws runs it through the owner's account, as on a guest, and is empty where ws runs as the owner.
func ExpectWrite(m *effecttest.Machine, prefix, path string) {
	line := strings.Join(claudecfg.WriteCommand(path), " ")
	if prefix != "" {
		line = prefix + " " + line
	}
	m.Results[line] = effecttest.Result{}
}
