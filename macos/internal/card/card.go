// Package card names the YubiKeys that the Mac logs in by, whose OpenPGP keys gpg's agent serves
// to ssh.
package card

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/loginkeys"
)

const (
	// Socket is where gpg's agent answers ssh, below the user's home.
	Socket = "~/.gnupg/S.gpg-agent.ssh"
	// Launch starts gpg's agent, and changes nothing where it runs. An app's ssh lacks Homebrew's
	// PATH, so it names gpgconf whole.
	Launch = "/opt/homebrew/bin/gpgconf --launch gpg-agent"
)

// Read returns the cards' keys of the environment's WS_KEYS, a list as one line of YAML, or of
// ws's own list where none is set. A line loses its comment, where gpg puts the card's
// serial. It refuses a list with no card, as the Mac logs in by a card alone.
func Read(getenv func(string) string) (loginkeys.List, error) {
	var keys loginkeys.List
	dec := yaml.NewDecoder(strings.NewReader(getenv("WS_KEYS")))
	dec.KnownFields(true)
	if err := dec.Decode(&keys); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("the environment's WS_KEYS is refused: %w", err)
	}
	if len(keys) == 0 {
		keys = loginkeys.Default()
	}
	cards := slices.DeleteFunc(keys, func(k loginkeys.Key) bool { return !k.Card })
	if len(cards) == 0 {
		return nil, errors.New("the environment's WS_KEYS holds no key with card: true, and the Mac logs in by " +
			"a card alone: add one, or unset WS_KEYS for ws's own keys")
	}
	for i, k := range cards {
		cards[i].Line = body(k.Line)
	}
	return cards, nil
}

// body is the line's type and base64, which name the key.
func body(line string) string {
	return strings.Join(strings.Fields(line)[:2], " ")
}

// Pub is the .pub of the card's key name, below the user's home.
func Pub(name string) string { return "~/.ssh/" + name + ".pub" }
