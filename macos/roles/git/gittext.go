// Package git reads git's files in /etc/ws, which git's units write, and says whether ~/.gitconfig
// includes ws's settings at its top.
package git

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/internal/gitcfg"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/internal/card"
)

const (
	// keygen is the script that gives ssh-keygen gpg's agent, which git signs through.
	keygen = etcws.Dir + "/agent-ssh-keygen"
	// cardKey is the script that prints the key that git signs by.
	cardKey = etcws.Dir + "/card-signing-key"
)

// Gh is the gh that git's credential command runs: the copy that git's unit keeps of mise's, in
// /usr/local/bin, which every shell's PATH holds.
const Gh = "/usr/local/bin/gh"

// Texts is git's files in /etc/ws, which facts build. Config is gitconfig, and Signers the allowed
// signers. Keygen is the script that signs through gpg's agent, and CardKey the one that prints a
// card's key.
type Texts struct{ Config, Keygen, CardKey, Signers string }

// TextsOf returns git's files in /etc/ws, which sign by any one of cards. It reads the allowed
// signers as they stand, as a card that left the list keeps its line there.
func TextsOf(m effect.Machine, home string, cards loginkeys.List) (Texts, error) {
	had, err := m.ReadRootFile(gitcfg.Signers)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Texts{}, fmt.Errorf("cannot read git's allowed signers: %w", err)
	}
	return Texts{
		Config:  config(gitcfg.Inputs{KeyCommand: cardKey, Gh: Gh, Program: keygen}),
		Keygen:  wrapper(home),
		CardKey: keyScript(home, cards),
		Signers: signers(cards, string(had)),
	}, nil
}

// config returns /etc/ws/gitconfig: its header, and the settings that ws shares with the server.
// ~/.gitconfig includes it at its top, so that its own settings win.
func config(in gitcfg.Inputs) string {
	return file.Header("#") + "\n" +
		"# ~/.gitconfig includes it at its top, so that its own settings win where both set one.\n" +
		gitcfg.Settings(gitcfg.Mac(), in)
}

// agent is the lines of a script that name gpg's agent, whatever agent the app that runs git has.
func agent(home string) string {
	return "SSH_AUTH_SOCK='" + sshcfg.Expand(card.Socket, home) + "'\nexport SSH_AUTH_SOCK\n"
}

// wrapper returns the script that gives ssh-keygen gpg's agent. A signingkey of the user's own skips
// the key's script, so this one starts a dead agent too.
func wrapper(home string) string {
	return "#!/bin/sh\n" + file.Header("#") + "\n" +
		"# git's gpg.ssh.program: ssh-keygen with gpg's agent, which serves the plugged-in card's key. It\n" +
		"# starts a dead agent before it signs. A check of a signature asks none.\n" +
		agent(home) +
		"[ \"$2\" != sign ] || " + card.Launch + "\n" +
		"exec ssh-keygen \"$@\"\n"
}

// keyScript returns the script that prints the first of cards' keys that gpg's agent lists. It
// holds the keys itself, as WS_KEYS is set for a setup alone, and no commit has it. git shows its
// stderr where it fails.
func keyScript(home string, cards loginkeys.List) string {
	var keys strings.Builder
	names := make([]string, len(cards))
	for i, k := range cards {
		keys.WriteString(k.Line + "\n")
		names[i] = k.Name
	}
	return "#!/bin/sh\n" + file.Header("#") + "\n" +
		"# git's gpg.ssh.defaultKeyCommand: the first card's key that gpg's agent lists, as it does for one\n" +
		"# plugged in. It starts a dead agent.\n" +
		agent(home) +
		card.Launch + "\n" +
		"listed=$(ssh-add -L) || [ $? != 2 ] || {\n" +
		"    echo \"" + card.NoAnswer + "\" >&2\n" +
		"    exit 1\n" +
		"}\n" +
		"while read -r key; do\n" +
		"    case \"$listed\" in *\"$key\"*) echo \"key::$key\" && exit ;; esac\n" +
		"done <<'END'\n" + keys.String() + "END\n" +
		"echo \"gpg's agent lists no key of " + strings.Join(names, ", ") + ": plug in one of these cards\" >&2\n" +
		"exit 1\n"
}

// signers returns /etc/ws/allowed_signers, a line a card, which trusts its key for git's email. Each
// line of had that names another key stays below them, as the commits that a retired card signed
// must verify still.
func signers(cards loginkeys.List, had string) string {
	var b strings.Builder
	b.WriteString("# " + file.Mark + ": a line for each card of WS_KEYS. A line of any other key stays, so that the\n" +
		"# commits of a retired card verify. Delete the line of a card that you trust no more.\n")
	for _, k := range cards {
		b.WriteString(gitcfg.Mac().Committer.Email + " " + k.Line + " " + k.Name + "\n")
	}
	for line := range strings.Lines(had) {
		line = strings.TrimSpace(line)
		pinned := slices.ContainsFunc(cards, func(k loginkeys.Key) bool { return strings.Contains(line+" ", " "+k.Line+" ") })
		if line != "" && line[0] != '#' && !pinned {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}
