package values

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/zadykian/ws/internal/claudecfg"
)

// Marketplaces are plugin marketplaces by the name that each gives itself: claude's own source
// object for each, as its user settings take it under extraKnownMarketplaces.
type Marketplaces map[string]claudecfg.Source

// marketplaceName is a name that claude makes a directory of, whole.
var marketplaceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// check refuses a name that is no directory's, or the toolkit's, whose entry of the settings would
// win with no word. It refuses a source that claude does not clone too: claude keeps a local
// directory in place, so setup would look for its clone at each run in vain.
func (ms Marketplaces) check() error {
	for _, name := range slices.Sorted(maps.Keys(ms)) {
		if !marketplaceName.MatchString(name) {
			return fmt.Errorf("WS_CLAUDE_MARKETPLACES names %q: a name takes letters, digits, dots, dashes and underscores, a letter or digit first", name)
		}
		if name == claudecfg.Toolkit {
			return fmt.Errorf("WS_CLAUDE_MARKETPLACES names %s, which is the toolkit's own: remove it, as every guest has the toolkit", name)
		}
		if s := ms[name]; (s.Source != "git" || s.URL == "" || s.Repo != "") &&
			(s.Source != "github" || s.Repo == "" || s.URL != "") {
			return fmt.Errorf("WS_CLAUDE_MARKETPLACES.%s has no source that ws takes: give {source: git, url: URL} or {source: github, repo: OWNER/NAME}", name)
		}
	}
	return nil
}
