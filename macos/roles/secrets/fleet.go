package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
	"filippo.io/age/plugin"
)

const (
	// FleetFile is the fleet key's identity in the clone, sealed to the Nano and the backup alone,
	// outside fnox.
	FleetFile = "fleet.age"
	// FleetLabel is the fleet key's recipient in fnox.toml, which every host opens the shared values
	// by, and a name that no host takes.
	FleetLabel = "fleet"
	// FleetTopic names the branches of the fleet key's rotations, ws/fleet-*. While one is open, a
	// host may be sent a key that main does not open.
	FleetTopic = "fleet"
	// NewFleetPage says how a person gives the fleet a new key.
	NewFleetPage = "macos/roles/secrets/README.md#a-new-fleet-key-by-hand"
)

// errFleetGone stops a command that needs the fleet key, whose file alone holds it: no host could be
// sent it.
var errFleetGone = fmt.Errorf("%s has the recipient %s, but %s is gone: restore it from the repository's history",
	SharedFile, FleetLabel, FleetFile)

// Age seals a file to age's recipients, and opens one by age's identities, armored so that a diff
// shows it as text.
type Age interface {
	Encrypt(plain []byte, to []string) ([]byte, error)
	Decrypt(sealed []byte, ids []string) ([]byte, error)
}

// PluginAge is age in ws's own process. A plugin's recipient or identity, as the Nano's, runs its
// plugin by PATH, and UI asks for the PIN and the touch. A nil UI takes X25519 keys alone.
type PluginAge struct{ UI *plugin.ClientUI }

// NewPluginAge is PluginAge whose plugin speaks on errOut, and asks on the terminal itself.
func NewPluginAge(errOut io.Writer) PluginAge {
	say := func(format string, v ...any) { _, _ = fmt.Fprintf(errOut, format+"\n", v...) }
	return PluginAge{UI: plugin.NewTerminalUI(say, say)}
}

// Encrypt seals plain to each recipient of to.
func (a PluginAge) Encrypt(plain []byte, to []string) ([]byte, error) {
	rs := make([]age.Recipient, 0, len(to))
	for _, s := range to {
		r, err := a.recipient(s)
		if err != nil {
			return nil, err
		}
		rs = append(rs, r)
	}
	var b bytes.Buffer
	aw := armor.NewWriter(&b)
	w, err := age.Encrypt(aw, rs...)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if err := aw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decrypt opens sealed by any identity of ids. An error never quotes an identity.
func (a PluginAge) Decrypt(sealed []byte, ids []string) ([]byte, error) {
	keys := make([]age.Identity, 0, len(ids))
	for _, s := range ids {
		if id, err := age.ParseX25519Identity(s); err == nil {
			keys = append(keys, id)
			continue
		}
		if a.UI == nil || !strings.HasPrefix(s, "AGE-PLUGIN-") {
			return nil, errors.New("an identity is neither an X25519 key nor a plugin's")
		}
		id, err := plugin.NewIdentity(s, a.UI)
		if err != nil {
			return nil, errors.New("a plugin's identity does not parse")
		}
		keys = append(keys, id)
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(sealed)), keys...)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func (a PluginAge) recipient(s string) (age.Recipient, error) {
	if r, err := age.ParseX25519Recipient(s); err == nil {
		return r, nil
	}
	if a.UI == nil {
		return nil, fmt.Errorf("%s is no X25519 recipient, and no plugin may run", s)
	}
	r, err := plugin.NewRecipient(s, a.UI)
	if err != nil {
		return nil, fmt.Errorf("%s is neither an X25519 recipient nor a plugin's: %w", s, err)
	}
	return r, nil
}

// newFleet makes a fleet identity in memory, and its file, sealed to the Nano and the backup alone.
func newFleet(a Age, nano, backup string) (*age.X25519Identity, []byte, error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, nil, fmt.Errorf("cannot make the fleet key: %w", err)
	}
	plain := []byte(id.String() + "\n")
	defer clear(plain)
	file, err := a.Encrypt(plain, []string{nano, backup})
	if err != nil {
		return nil, nil, fmt.Errorf("cannot seal the fleet key to the Nano and the backup: %w", err)
	}
	return id, file, nil
}

// OpenFleet opens the clone's fleet.age by the identities of fnox's key file, the Nano's stub among
// them, which asks for its PIN and a touch. It refuses a key that is not fnox.toml's recipient fleet,
// as it opens no shared value. The identity stays in memory, and no error quotes it.
func OpenFleet(c *Clone, a Age, keyFile string) (*age.X25519Identity, error) {
	conf, found, err := ReadConfig(c.M, path.Join(c.Dir, SharedFile), SharedProvider)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errNotSetUp
	}
	if conf.Recipients[FleetLabel] == "" {
		return nil, fmt.Errorf("%s has no recipient %s: run ws macos secrets init first", SharedFile, FleetLabel)
	}
	sealed, err := c.M.ReadFile(path.Join(c.Dir, FleetFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errFleetGone
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", FleetFile, err)
	}
	text, err := c.M.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read fnox's key file %s: %w", keyFile, err)
	}
	defer clear(text)
	var ids []string
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "AGE-") {
			ids = append(ids, line)
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("fnox's key file %s holds no age identity: run ws macos secrets init", keyFile)
	}
	plain, err := a.Decrypt(sealed, ids)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s by the Nano: %w: give its PIN and a touch", FleetFile, err)
	}
	defer clear(plain)
	id, err := age.ParseX25519Identity(strings.TrimSpace(string(plain)))
	if err != nil {
		// The parser's error may quote the text, which is the secret.
		return nil, fmt.Errorf("%s holds no X25519 identity", FleetFile)
	}
	if id.Recipient().String() != conf.Recipients[FleetLabel] {
		return nil, fmt.Errorf("%s holds another key than the recipient %s of %s: drop that recipient by a pull request, "+
			"then run ws macos secrets init, as %s says", FleetFile, FleetLabel, SharedFile, NewFleetPage)
	}
	return id, nil
}
