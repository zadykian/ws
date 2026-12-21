package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"time"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/values"
)

// Change is a change of the secrets repository in progress, in a temporary clone of its main. Each
// edit goes into the clone at once, where fnox reads it, and Land lands the edited files alone.
type Change struct {
	// Sleep and Now are the clock of Land's wait for the checks: nil takes the real ones.
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time

	clone   *Clone
	keyFile string
	// files are the clone's fnox files as the edits left them. An edit puts new Files in place.
	files Files
	// edited are the files that Land lands, and stale those of them whose values are not encrypted
	// to their recipients yet.
	edited, stale []string
}

// OpenChange opens a change of the repository that the tree names, whose fnox runs with keyFile and
// getenv's PATH. It refuses while a pull request of ws's is open there. then ends the refusal with
// the caller's way on, where it has one.
func OpenChange(ctx context.Context, m effect.Machine, getenv func(string) string, keyFile, then string) (*Change, error) {
	repo, err := RepoOf(m, Tree)
	if err != nil {
		return nil, err
	}
	clone, err := Open(ctx, m, repo)
	if err != nil {
		return nil, err
	}
	clone.FnoxEnv = fnoxEnv(getenv, keyFile)
	c := &Change{clone: clone, keyFile: keyFile}
	if err := c.refuseWaiting(ctx, then); err != nil {
		c.Close(ctx)
		return nil, err
	}
	if err := c.read(); err != nil {
		c.Close(ctx)
		return nil, err
	}
	return c, nil
}

// read takes the clone's fnox files as they are, which fnox edits too.
func (c *Change) read() (err error) {
	c.files, err = readFiles(c.clone.M, c.clone.Dir)
	return err
}

// refuseWaiting refuses while another change waits to land. A second one could undo it, or have a
// host sent a key that main may never take.
func (c *Change) refuseWaiting(ctx context.Context, then string) error {
	urls, err := c.waiting(ctx)
	if err != nil || len(urls) == 0 {
		return err
	}
	if then != "" {
		then = ", " + then
	}
	return fmt.Errorf("a change of the secrets waits in %s: merge it once its checks pass, or close it%s",
		values.List(urls), then)
}

// Close removes the change's clone, whether it landed or not.
func (c *Change) Close(ctx context.Context) { c.clone.Close(ctx) }

// Fleet opens fleet.age by the identities of fnox's key file, the Nano's stub among them, which asks
// for its PIN and a touch. It refuses a key that is not fnox.toml's recipient fleet, as it opens no
// shared value. The identity stays in memory, and no error quotes it.
func (c *Change) Fleet(a Age) (*age.X25519Identity, error) {
	shared, err := c.files.shared()
	if err != nil {
		return nil, err
	}
	if shared[FleetLabel] == "" {
		return nil, fmt.Errorf("%s has no recipient %s: run ws macos secrets init first", SharedFile, FleetLabel)
	}
	if err := c.holdsFleet(); err != nil {
		return nil, err
	}
	sealed, err := c.clone.M.ReadFile(path.Join(c.clone.Dir, FleetFile))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", FleetFile, err)
	}
	id, err := openFleet(c.clone.M, a, sealed, c.keyFile)
	if err != nil {
		return nil, err
	}
	if id.Recipient().String() != shared[FleetLabel] {
		return nil, fmt.Errorf("%s holds another key than the recipient %s of %s: drop that recipient by a pull request, "+
			"then run ws macos secrets init, as %s says", FleetFile, FleetLabel, SharedFile, NewFleetPage)
	}
	return id, nil
}

// holdsFleet refuses a clone without fleet.age, where fnox.toml names its recipient: its key is
// lost, and no host could be sent it.
func (c *Change) holdsFleet() error {
	_, err := c.clone.M.Stat(path.Join(c.clone.Dir, FleetFile))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s has the recipient %s, but %s is gone: restore it from the repository's history",
			SharedFile, FleetLabel, FleetFile)
	}
	return err
}

// Start sets the repository up: a new fnox.toml of the recipients nano and backup and of a new fleet
// key, whose file is sealed to the two alone.
func (c *Change) Start(a Age, nano, backup string) error {
	id, sealed, err := newFleet(a, nano, backup)
	if err != nil {
		return err
	}
	text, err := Start(nano, backup, id.Recipient().String())
	if err != nil {
		return err
	}
	out := maps.Clone(c.files)
	out[SharedFile] = text
	if err := c.write(FleetFile, sealed); err != nil {
		return err
	}
	return c.put(out, SharedFile)
}

// NewFleet makes a new fleet key, sealed in fleet.age to the Nano and the backup alone, and makes it
// fnox.toml's recipient fleet. It returns the key for the hosts, which nothing else holds in the clear.
func (c *Change) NewFleet(a Age) (*age.X25519Identity, error) {
	shared, err := c.files.shared()
	if err != nil {
		return nil, err
	}
	id, sealed, err := newFleet(a, shared[NanoLabel], shared[BackupLabel])
	if err != nil {
		return nil, err
	}
	e := edit{out: maps.Clone(c.files)}
	if err := e.apply(SharedFile, func(r map[string]string) { r[FleetLabel] = id.Recipient().String() }); err != nil {
		return nil, err
	}
	if err := c.write(FleetFile, sealed); err != nil {
		return nil, err
	}
	return id, c.setRecipients(e.out, e.changed)
}

// SetHostKey makes key, a host's secrets key, the recipient of hostname's label in its profile
// alone, as setHostKey does.
func (c *Change) SetHostKey(hostname, key string) error {
	out, changed, err := setHostKey(c.files, hostname, key)
	if err != nil {
		return err
	}
	return c.setRecipients(out, changed)
}

// DropLabel takes the label hostname out of every file's recipients, and says whether one held it.
func (c *Change) DropLabel(hostname string) (held bool, err error) {
	out, changed, err := dropLabel(c.files, hostname)
	if err != nil {
		return false, err
	}
	return len(changed) > 0, c.setRecipients(out, changed)
}

// Declare declares the input name in fnox.toml as an empty value. The values that an edit left stale
// are encrypted first.
func (c *Change) Declare(ctx context.Context, name string) error {
	if err := c.encrypt(ctx); err != nil {
		return err
	}
	// fnox set reads the value from stdin, and stores none as an empty one.
	if _, err := c.clone.Fnox(ctx, []byte{}, "set", name, "--provider", SharedProvider); err != nil {
		return fmt.Errorf("cannot declare the input %s in %s: %w", name, SharedFile, err)
	}
	c.edited = with(c.edited, SharedFile)
	return c.read()
}

// setRecipients puts out in place, whose recipients differ in the files changed. Land encrypts
// their values again.
func (c *Change) setRecipients(out Files, changed []string) error {
	c.stale = with(c.stale, changed...)
	return c.put(out, changed...)
}

// put writes the files changed of out, and keeps out as the clone's.
func (c *Change) put(out Files, changed ...string) error {
	for _, name := range changed {
		if err := c.write(name, out[name]); err != nil {
			return err
		}
	}
	c.files = out
	return nil
}

func (c *Change) write(name string, data []byte) error {
	if err := c.clone.M.WriteFile(path.Join(c.clone.Dir, name), data, 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	c.edited = with(c.edited, name)
	return nil
}

// encrypt encrypts the values of each stale file again, to the recipients that it holds now. A file
// of no value has nothing to encrypt, so fnox runs on none. fnox asks for the Nano's PIN and touch
// on the terminal.
func (c *Change) encrypt(ctx context.Context) error {
	if len(c.stale) == 0 {
		return nil
	}
	for _, name := range c.stale {
		held, err := hasSecrets(c.files[name])
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", name, err)
		}
		if !held {
			continue
		}
		args := []string{"reencrypt", "-p", providerOf(name), "-f"}
		if m := profileFileName.FindStringSubmatch(name); m != nil {
			args = append([]string{"-P", m[1]}, args...)
		}
		if err := c.clone.FnoxPass(ctx, args...); err != nil {
			return fmt.Errorf("cannot encrypt the values of %s again: %w", name, err)
		}
	}
	c.stale = nil
	return c.read()
}
