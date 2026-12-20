// Package shellcfg is what both sides' shells share: ws's zshrc and its configs of starship and
// atuin. The Mac's zsh role writes them all, and the guest's shell role the two configs.
package shellcfg

import "github.com/zadykian/ws/internal/etcws"

// Starship is where both sides keep starship.toml, which the shells' STARSHIP_CONFIG names.
const Starship = etcws.Dir + "/starship.toml"

// AtuinDir is where both sides keep atuin.toml, as config.toml, which the shells' ATUIN_CONFIG_DIR
// names.
const AtuinDir = etcws.Dir + "/atuin"

// Zshrc is where every side keeps the zshrc, which ~/.zshrc sources, and Side the side's own lines,
// which the zshrc sources first.
const (
	Zshrc = etcws.Dir + "/zshrc"
	Side  = etcws.Dir + "/zshrc.side"
)
