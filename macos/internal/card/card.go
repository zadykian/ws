// Package card names the YubiKeys that the Mac logs in by, whose OpenPGP keys gpg's agent serves
// to ssh.
package card

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/sshcfg"
)

const (
	// Socket is where gpg's agent answers ssh, below the user's home.
	Socket = "~/.gnupg/S.gpg-agent.ssh"
	// Launch starts gpg's agent, and changes nothing where it runs. An app's ssh lacks Homebrew's
	// PATH, so it names gpgconf whole.
	Launch = "/opt/homebrew/bin/gpgconf --launch gpg-agent"
	// NoAnswer is the error where ssh-add exits 2, as no agent answers it on Socket.
	NoAnswer = "gpg's agent does not answer on " + Socket + ": start it by gpgconf --launch gpg-agent"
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
	fields := strings.Fields(line)
	return strings.Join(fields[:min(2, len(fields))], " ")
}

// Listed returns the first of cards whose key gpg's agent lists, as it does for one plugged in. It
// signs nothing, so it asks for no PIN and no touch.
func Listed(ctx context.Context, m effect.Machine, home string, cards loginkeys.List) (loginkeys.Key, error) {
	out, err := m.Run(ctx, "env", AgentEnv(home), "ssh-add", "-L")
	var listed []string
	for line := range strings.Lines(string(out)) {
		listed = append(listed, body(line))
	}
	names := make([]string, len(cards))
	for i, k := range cards {
		if slices.Contains(listed, body(k.Line)) {
			return k, nil
		}
		names[i] = k.Name
	}
	// ssh-add exits 2 where no agent answers, and 1 with no word on stderr where it lists no key.
	var exit interface{ ExitCode() int }
	var said *exec.ExitError
	switch coded := errors.As(err, &exit); {
	case coded && exit.ExitCode() == 2:
		return loginkeys.Key{}, errors.New(NoAnswer)
	case err != nil && (!coded || errors.As(err, &said) && len(said.Stderr) > 0):
		return loginkeys.Key{}, fmt.Errorf("cannot list the keys of gpg's agent: %w", err)
	}
	return loginkeys.Key{}, fmt.Errorf("gpg's agent lists no key of %s: plug in one of WS_KEYS's cards", strings.Join(names, ", "))
}

// AgentEnv is the setting that has ssh-add ask gpg's agent, whatever agent the shell names.
func AgentEnv(home string) string { return "SSH_AUTH_SOCK=" + sshcfg.Expand(Socket, home) }

// Pub is the .pub of the card's key name, below the user's home.
func Pub(name string) string { return "~/.ssh/" + name + ".pub" }
