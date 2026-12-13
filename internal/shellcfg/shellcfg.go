// Package shellcfg is what both sides' shells share: ws's configs of starship and atuin. The
// guest's shell role and the Mac's zsh role each write them.
package shellcfg

import "github.com/zadykian/ws/internal/etcws"

// Starship is where both sides keep starship.toml, which the shells' STARSHIP_CONFIG names.
const Starship = etcws.Dir + "/starship.toml"
