// Package gitcfg holds git's settings that ws and the Mac both write, as pure text.
package gitcfg

import (
	"strings"

	"github.com/zadykian/ws/internal/etcws"
)

// Identity is a name and an email that a commit holds.
type Identity struct{ Name, Email string }

// Commits is who each commit of a side names: its author, and its committer, git's user.
type Commits struct{ Author, Committer Identity }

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

// Mac is who the Mac's commits name: the maintainer, as author and committer.
func Mac() Commits { return Commits{Author: Maintainer(), Committer: Maintainer()} }

// Signers is the allowed signers file, root's, the same path on both sides.
const Signers = etcws.Dir + "/allowed_signers"

// Inputs are the values of the settings.
type Inputs struct {
	// Key is the signing key's .pub and Gh GitHub's CLI, each as an absolute path. Program is
	// gpg.ssh.program, or empty to sign with ssh-keygen as found. An empty Gh gives git no
	// credential program, as a guest reaches GitHub by its host's git proxy.
	Key, Gh, Program string
	// KeyCommand is gpg.ssh.defaultKeyCommand, which prints the signing key. It stands for a Key,
	// where the key that signs is only known at the commit. git runs it where no Key is set.
	KeyCommand string
}

// Settings returns the config text for who's commits, their signing and gh's credentials. The
// email and gh's command stay bare, as gh auth setup-git writes them.
func Settings(who Commits, in Inputs) string {
	var b strings.Builder
	id := who.Committer
	b.WriteString("[user]\n\tname = " + quote(id.Name) + "\n\temail = " + id.Email + "\n")
	if in.Key != "" {
		b.WriteString("# Each commit and tag signed with the machine's SSH key, which the allowed signers file " +
			"trusts for the\n# email above. The public key's path, as an agent holds the key, and ssh-keygen " +
			"finds it there by\n# its public half.\n")
		b.WriteString("\tsigningkey = " + quote(in.Key) + "\n")
	}
	if who.Author != who.Committer {
		b.WriteString("# The author is the App's bot, which GitHub links to the App. The committer above is the\n" +
			"# maintainer, whose account holds the signing key that GitHub verifies a commit by.\n")
		b.WriteString("[author]\n\tname = " + quote(who.Author.Name) + "\n\temail = " + who.Author.Email + "\n")
	}
	b.WriteString("[gpg]\n\tformat = ssh\n")
	b.WriteString("[gpg \"ssh\"]\n\tallowedSignersFile = " + quote(Signers) + "\n")
	if in.KeyCommand != "" {
		b.WriteString("# Each commit and tag signed with the key that this command prints, which the allowed " +
			"signers file\n# trusts. No user.signingkey names a key, as git would sign by it alone.\n")
		b.WriteString("\tdefaultKeyCommand = " + quote(in.KeyCommand) + "\n")
	}
	if in.Program != "" {
		b.WriteString("# ssh-keygen with the agent that holds the key, which the program names, so that a shell, a\n" +
			"# unit and an IDE sign alike, whatever agent their environment names.\n")
		b.WriteString("\tprogram = " + quote(in.Program) + "\n")
	}
	b.WriteString("[commit]\n\tgpgsign = true\n[tag]\n\tgpgsign = true\n")
	b.WriteString("# A fetch drops the remote-tracking branches that the remote deleted, a landed pull " +
		"request's\n# say, so that Zed's and lazygit's branch lists hold none.\n")
	b.WriteString("[fetch]\n\tprune = true\n")
	if in.Gh == "" {
		return b.String()
	}
	b.WriteString("# GitHub CLI's credential helper, byte for byte as `gh auth setup-git` writes it, the " +
		"space after\n# the empty helper's = included, so that running that changes nothing here. The " +
		"empty helper\n# drops any set before it.\n")
	for _, host := range []string{"github.com", "gist.github.com"} {
		b.WriteString("[credential \"https://" + host + "\"]\n\thelper = \n")
		b.WriteString("\thelper = !" + in.Gh + " auth git-credential\n")
	}
	return b.String()
}

// quote puts s in quotes for a git config file, with \ and " escaped.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
