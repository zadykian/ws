// Package secrets is the host's keeper: the age identity that opens its guests' secrets, sealed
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
	// KeeperDir holds the keeper's sealed identity and its recipient.
	KeeperDir = "/var/lib/ws/keeper"
	// KeeperCred is the sealed identity, which the secrets task opens into its tmpfs.
	KeeperCred = KeeperDir + "/keeper.cred"
	// KeeperName is the seal's name, which a decrypt must give.
	KeeperName = "ws-keeper"
	credMode   = fs.FileMode(0o600)
	pubMode    = fs.FileMode(0o644)
	// Reset is the runbook's step after a keeper that no longer opens, which a run never replaces.
	Reset = "a TPM turned on, off or cleared, or a new board, needs the reset of ubuntu/runbook.md#the-keys-reset"
)

// Keeper is the keeper's directory and its identity, made once.
func Keeper(m effect.Machine) []resource.Resource {
	return []resource.Resource{
		// /var/lib/ws is another unit's too, so a run only makes it, as Dir needs its parent.
		file.Dir{M: m, Path: path.Dir(KeeperDir), Mode: 0o755, CreateOnly: true},
		file.Dir{M: m, Path: KeeperDir, Mode: 0o755},
		keeper{m: m},
	}
}

// keeper is the identity. One that stands but does not open fails: a new one would no longer
// open the secrets that the Mac sealed to the old recipient.
type keeper struct{ m effect.Machine }

func (r keeper) Plan(ctx context.Context) ([]resource.Change, error) {
	a, err := r.m.RootAttrs(KeeperCred)
	if errors.Is(err, fs.ErrNotExist) {
		return []resource.Change{makeKeeper{m: r.m, key: kind.SealKey(r.m)}}, nil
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
		cs = append(cs, setMode{m: r.m, path: KeeperCred, mode: credMode})
	}
	text, err := r.m.ReadFile(agekey.KeeperPub)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil || !bytes.Equal(text, []byte(recipient+"\n")) {
		return append(cs, writePub{m: r.m, recipient: recipient}), nil
	}
	if a, err := r.m.RootAttrs(agekey.KeeperPub); err != nil {
		return nil, err
	} else if want := (effect.Attrs{Mode: pubMode}); a != want {
		cs = append(cs, setMode{m: r.m, path: agekey.KeeperPub, mode: pubMode})
	}
	return cs, nil
}

// Recipient opens the keeper in ws's memory and returns its recipient, the identity discarded.
func Recipient(ctx context.Context, m effect.Machine) (string, error) {
	text, err := m.Run(ctx, "systemd-creds", "decrypt", "--name="+KeeperName, "--newline=no", KeeperCred, "-")
	defer clear(text)
	if err != nil {
		return "", fmt.Errorf("the keeper %s does not open, and stays: %w: %s", KeeperCred, err, Reset)
	}
	id, err := age.ParseX25519Identity(strings.TrimSpace(string(text)))
	if err != nil {
		return "", fmt.Errorf("the keeper %s holds no age identity, and stays: %s", KeeperCred, Reset)
	}
	return id.Recipient().String(), nil
}

// makeKeeper makes the identity in ws's memory and seals it, so no clear copy touches a disk.
type makeKeeper struct {
	m   effect.Machine
	key string
}

func (c makeKeeper) String() string {
	return "make the keeper " + KeeperCred + ", sealed by the key " + c.key + ", and its " + agekey.KeeperPub
}

func (c makeKeeper) Apply(ctx context.Context) error {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return err
	}
	plain := []byte(id.String() + "\n")
	defer clear(plain)
	sealed, err := c.m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key="+c.key, "--name="+KeeperName, "-", "-")
	if err != nil {
		return err
	}
	if err := c.m.WriteAtomic(KeeperCred, sealed, effect.Attrs{Mode: credMode}); err != nil {
		return err
	}
	return writePub{m: c.m, recipient: id.Recipient().String()}.Apply(ctx)
}

// writePub writes the recipient again, from the keeper: the maintainer may have removed it.
type writePub struct {
	m         effect.Machine
	recipient string
}

func (c writePub) String() string { return "write " + agekey.KeeperPub + " from the keeper" }

func (c writePub) Apply(context.Context) error {
	return c.m.WriteAtomic(agekey.KeeperPub, []byte(c.recipient+"\n"), effect.Attrs{Mode: pubMode})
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
