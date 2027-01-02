// Package gitcfg holds the identities, paths and include that git's config takes on both sides, and
// reads a ~/.gitconfig for what ws refuses or tells, as pure text.
package gitcfg

import "github.com/zadykian/ws/internal/etcws"

// Identity is a name and an email that a commit holds.
type Identity struct{ Name, Email string }

// Maintainer is the maintainer's own account.
func Maintainer() Identity { return Identity{Name: "zadykian", Email: "me@zadykian.dev"} }

// Bot is the GitHub App's bot, which GitHub links to the App. Its address starts with the bot's
// user ID, which GitHub links by, so a rename of the App leaves its commits linked.
func Bot() Identity {
	return Identity{Name: "ws-author[bot]", Email: "366059182+ws-author[bot]@users.noreply.github.com"}
}

// ReviewBot is the reviewer App's bot, its address in the form of Bot's.
func ReviewBot() Identity {
	return Identity{Name: "ws-review[bot]", Email: "367934234+ws-review[bot]@users.noreply.github.com"}
}

// Signers is the allowed signers file, root's, the same path on both sides.
const Signers = etcws.Dir + "/allowed_signers"
