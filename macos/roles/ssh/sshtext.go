package ssh

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/update"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/internal/card"
)

// awaitCommand is what ssh's config runs before each session: %C names the machine's socket, and
// the shell's parent is the ssh.
const awaitCommand = update.File + " macos ssh await %C $PPID"

// Text returns /etc/ws/ssh_config: a block for each of hosts, which offers the cards' keys
// through gpg's agent. It stops where a Host of ~/.ssh/config names a server. It stops where ssh
// refuses the text, alone or read whole with ~/.ssh/config and the system's file, so that a
// bootstrap stops before any change. It reads as the user, and writes in a scratch directory alone.
// With no host there is nothing for ssh to read.
func Text(ctx context.Context, m effect.Machine, home string, cards loginkeys.List, hosts []sshcfg.Host) (string, error) {
	u, err := readUserConfig(m, home)
	if err != nil {
		return "", err
	}
	if err := ownHost(u.Text, hosts); err != nil {
		return "", err
	}
	pubs := make([]string, len(cards))
	for i, k := range cards {
		pubs[i] = card.Pub(k.Name)
	}
	text := sshcfg.Config(sshcfg.Inputs{
		Hosts:        hosts,
		Patterns:     sshcfg.IgnoreUnknown(u.Text, "UseKeychain"),
		IdentityPubs: pubs, IdentityAgent: card.Socket, AgentLaunch: card.Launch, Await: awaitCommand,
	})
	if len(hosts) == 0 {
		return text, nil
	}
	if err := validate(ctx, m, home, u, hosts, []byte(text)); err != nil {
		return "", err
	}
	return text, nil
}

// readUserConfig reads ~/.ssh/config, through a link, and where its Include of /etc/ws/ssh_config
// is. A missing file is none.
func readUserConfig(m effect.Machine, home string) (userConfig, error) {
	path := home + "/.ssh/config"
	text, err := m.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return userConfig{}, nil
	}
	if err != nil {
		return userConfig{}, fmt.Errorf("cannot read %s: %w", path, err)
	}
	u := userConfig{Exists: true, Text: string(text)}
	_, u.IncludeLine = sshcfg.IncludeAt(u.Text, sshcfg.File)
	return u, nil
}
