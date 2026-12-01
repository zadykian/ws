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
	// Reset is the runbook's step after a secrets key that no longer opens, which a run never replaces.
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

// secrets key is the identity. One that stands but does not open fails: a new one would no longer
// open the secrets that the Mac sealed to the old recipient.
type secretsKey struct{ m effect.Machine }

func (r secretsKey) Plan(ctx context.Context) ([]resource.Change, error) {
	a, err := r.m.RootAttrs(KeyCred)
	if errors.Is(err, fs.ErrNotExist) {
		return []resource.Change{makeSecretsKey{m: r.m, key: kind.SealKey(r.m)}}, nil
	}
	if err != nil {
		return nil, err
	}
	recipient, err := Recipient(ctx, r.m)
	if err != nil {
		return nil, err
	}
	var cs []resource.Change
	if want := (effect.Attrs{Mode: credMode}); a != want {
		cs = append(cs, setMode{m: r.m, path: KeyCred, mode: credMode})
	}
	text, err := r.m.ReadFile(agekey.SecretsKeyPub)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil || !bytes.Equal(text, []byte(recipient+"\n")) {
		return append(cs, writePub{m: r.m, recipient: recipient}), nil
	}
	if a, err := r.m.RootAttrs(agekey.SecretsKeyPub); err != nil {
		return nil, err
	} else if want := (effect.Attrs{Mode: pubMode}); a != want {
		cs = append(cs, setMode{m: r.m, path: agekey.SecretsKeyPub, mode: pubMode})
	}
	return cs, nil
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

// setMode sets a file root's with mode.
type setMode struct {
	m    effect.Machine
	path string
	mode fs.FileMode
}

func (c setMode) String() string {
	return fmt.Sprintf("set owner 0:0 and mode %o of %s", c.mode, c.path)
}

func (c setMode) Apply(context.Context) error {
	if err := c.m.Chown(c.path, 0, 0); err != nil {
		return err
	}
	return c.m.Chmod(c.path, c.mode)
}
