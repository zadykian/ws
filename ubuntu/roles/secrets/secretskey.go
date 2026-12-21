// Package secrets is the host's secrets key: the age identity that opens its guests' secrets, sealed
// by the host's key, and by its TPM where it has one.
package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/agekey"
)

const (
	// KeyDir holds the secrets key's sealed identity and its recipient.
	KeyDir = "/var/lib/ws/secrets-key"
	// KeyCred is the sealed identity, which the secrets task opens into its tmpfs.
	KeyCred = KeyDir + "/secrets-key.cred"
	// KeyName is the seal's name, which a decrypt must give.
	KeyName  = "ws-secrets-key"
	credMode = fs.FileMode(0o600)
	pubMode  = fs.FileMode(0o644)
	// Reset is the runbook's step for a secrets key that fails to open, which a run never replaces.
	Reset = "a TPM turned on, off or cleared, or a new board, needs the reset of ubuntu/runbook.md#the-keys-reset"
)

// Key is the secrets key's directory and its identity, made once.
func Key(m effect.Machine) []resource.Resource {
	return []resource.Resource{
		// /var/lib/ws is another unit's too, so a run only makes it, as Dir needs its parent.
		file.Dir{M: m, Path: path.Dir(KeyDir), Mode: 0o755, CreateOnly: true},
		file.Dir{M: m, Path: KeyDir, Mode: 0o755},
		secretsKey{m: m},
	}
}

// secretsKey is the identity, made once. One that stands but does not open fails: a new one would
// not open the secrets that the Mac sealed to the old recipient.
type secretsKey struct{ m effect.Machine }

func (r secretsKey) Plan(ctx context.Context) ([]resource.Change, error) {
	// Both are asked before the decrypt, so that a link's target never reads as a key to reset.
	key, keyErr := file.Owned{M: r.m, Path: KeyCred, Mode: credMode}.Plan(ctx)
	pub, pubErr := file.Owned{M: r.m, Path: agekey.SecretsKeyPub, Mode: pubMode}.Plan(ctx)
	for _, err := range []error{keyErr, pubErr} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if keyErr != nil {
		return []resource.Change{makeSecretsKey{m: r.m, key: kind.SealKey(r.m)}}, nil
	}
	recipient, err := Recipient(ctx, r.m)
	if err != nil {
		return nil, err
	}
	text, err := r.m.ReadFile(agekey.SecretsKeyPub)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil || !bytes.Equal(text, []byte(recipient+"\n")) {
		return append(key, writePub{m: r.m, recipient: recipient}), nil
	}
	return append(key, pub...), nil
}

// Recipient opens the secrets key in ws's memory and returns its recipient, the identity discarded.
func Recipient(ctx context.Context, m effect.Machine) (string, error) {
	text, err := m.Run(ctx, "systemd-creds", "decrypt", "--name="+KeyName, "--newline=no", KeyCred, "-")
	defer clear(text)
	if err != nil {
		return "", fmt.Errorf("the secrets key %s does not open, and stays: %w: %s", KeyCred, err, Reset)
	}
	id, err := age.ParseX25519Identity(strings.TrimSpace(string(text)))
	if err != nil {
		return "", fmt.Errorf("the secrets key %s holds no age identity, and stays: %s", KeyCred, Reset)
	}
	return id.Recipient().String(), nil
}

// makeSecretsKey makes the identity in ws's memory and seals it, so no clear copy touches a disk.
type makeSecretsKey struct {
	m   effect.Machine
	key string
}

func (c makeSecretsKey) String() string {
	return "make the secrets key " + KeyCred + ", sealed by the key " + c.key + ", and its " + agekey.SecretsKeyPub
}

func (c makeSecretsKey) Apply(ctx context.Context) error {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return err
	}
	plain := []byte(id.String() + "\n")
	defer clear(plain)
	sealed, err := c.m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key="+c.key, "--name="+KeyName, "-", "-")
	if err != nil {
		return err
	}
	if err := c.m.WriteAtomic(KeyCred, sealed, effect.Attrs{Mode: credMode}); err != nil {
		return err
	}
	return writePub{m: c.m, recipient: id.Recipient().String()}.Apply(ctx)
}

// writePub writes the recipient again, from the secrets key: the maintainer may have removed it.
type writePub struct {
	m         effect.Machine
	recipient string
}

func (c writePub) String() string { return "write " + agekey.SecretsKeyPub + " from the secrets key" }

func (c writePub) Apply(context.Context) error {
	return c.m.WriteAtomic(agekey.SecretsKeyPub, []byte(c.recipient+"\n"), effect.Attrs{Mode: pubMode})
}
