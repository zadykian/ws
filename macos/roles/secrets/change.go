package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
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
	// shared is the clone's fnox.toml as the edits left it, nil where the clone holds none.
	shared []byte
	// edited are the files that Land lands. stale tells that fnox.toml's values are not encrypted to
	// its recipients yet.
	edited []string
	stale  bool
}

// errNotSetUp stops a change to a repository that init has not set up.
var errNotSetUp = errors.New("the secrets repository is not set up: run ws macos secrets init")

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

// read takes the clone's fnox.toml, which fnox edits too.
func (c *Change) read() error {
	text, err := c.clone.M.ReadFile(path.Join(c.clone.Dir, SharedFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot read %s: %w", SharedFile, err)
	}
	c.shared = text
	return nil
}

// config reads fnox.toml as the edits left it. It reports false where the clone holds none.
func (c *Change) config() (Config, bool, error) {
	if c.shared == nil {
		return Config{}, false, nil
	}
	conf, err := parseConfig(c.shared)
	if err != nil {
		return Config{}, false, fmt.Errorf("%s: %w", SharedFile, err)
	}
	return conf, true, nil
}

// recipients are fnox.toml's, the Nano's and the backup's among them. Without the two, init has not
// set the repository up.
func (c *Change) recipients() (map[string]string, error) {
	conf, _, err := c.config()
	if err != nil {
		return nil, err
	}
	if conf.Recipients[NanoLabel] == "" || conf.Recipients[BackupLabel] == "" {
		return nil, errNotSetUp
	}
	return conf.Recipients, nil
}

// allRecipients are the recipients with the fleet key's among them, without which no host opens a
// value.
func (c *Change) allRecipients() (map[string]string, error) {
	recipients, err := c.recipients()
	if err != nil {
		return nil, err
	}
	if recipients[FleetLabel] == "" {
		return nil, fmt.Errorf("%s has no recipient %s: run ws macos secrets init first", SharedFile, FleetLabel)
	}
	return recipients, nil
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
	recipients, err := c.allRecipients()
	if err != nil {
		return nil, err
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
	if id.Recipient().String() != recipients[FleetLabel] {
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
	if err := c.putShared(text); err != nil {
		return err
	}
	return c.write(FleetFile, sealed)
}

// NewFleet makes a new fleet key, sealed in fleet.age to the Nano and the backup alone, and makes it
// fnox.toml's recipient fleet. It returns the key for the hosts, which nothing else holds in the clear.
func (c *Change) NewFleet(a Age) (*age.X25519Identity, error) {
	recipients, err := c.recipients()
	if err != nil {
		return nil, err
	}
	id, sealed, err := newFleet(a, recipients[NanoLabel], recipients[BackupLabel])
	if err != nil {
		return nil, err
	}
	recipients[FleetLabel] = id.Recipient().String()
	text, err := WithRecipients(c.shared, recipients)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", SharedFile, err)
	}
	if err := c.putShared(text); err != nil {
		return nil, err
	}
	c.stale = true
	return id, c.write(FleetFile, sealed)
}

// Declare declares the input name in fnox.toml as an empty value. Stale values are encrypted first.
func (c *Change) Declare(ctx context.Context, name string) error {
	if err := c.encrypt(ctx); err != nil {
		return err
	}
	// fnox set stores an empty stdin as an empty value.
	if err := c.fnoxSet(ctx, name, []byte{}); err != nil {
		return fmt.Errorf("cannot declare the input %s in %s: %w", name, SharedFile, err)
	}
	return nil
}

// Set gives the input name the value in fnox.toml, which may lack the name. Stale values are
// encrypted first. A name that the file holds is removed before, as fnox set keeps its default.
func (c *Change) Set(ctx context.Context, name string, value []byte) error {
	if _, err := c.allRecipients(); err != nil {
		return err
	}
	if err := c.encrypt(ctx); err != nil {
		return err
	}
	conf, _, err := c.config()
	if err != nil {
		return err
	}
	if slices.Contains(conf.Secrets, name) {
		if _, err := c.clone.Fnox(ctx, nil, "remove", name); err != nil {
			return fmt.Errorf("cannot take the old %s out of %s: %w", name, SharedFile, err)
		}
	}
	if err := c.fnoxSet(ctx, name, value); err != nil {
		return fmt.Errorf("cannot set the input %s in %s: %w", name, SharedFile, err)
	}
	return nil
}

// fnoxSet runs fnox set of name in fnox.toml, which reads the value from stdin.
func (c *Change) fnoxSet(ctx context.Context, name string, value []byte) error {
	if _, err := c.clone.Fnox(ctx, value, "set", name, "--provider", SharedProvider); err != nil {
		return err
	}
	c.markEdited(SharedFile)
	return c.read()
}

// putShared writes text as the clone's fnox.toml.
func (c *Change) putShared(text []byte) error {
	if err := c.write(SharedFile, text); err != nil {
		return err
	}
	c.shared = text
	return nil
}

func (c *Change) write(name string, data []byte) error {
	if err := c.clone.M.WriteFile(path.Join(c.clone.Dir, name), data, 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	c.markEdited(name)
	return nil
}

func (c *Change) markEdited(name string) {
	if !slices.Contains(c.edited, name) {
		c.edited = append(c.edited, name)
	}
}

// encrypt encrypts fnox.toml's stale values again, to the recipients that it holds now. With no
// value there is nothing to encrypt, so fnox does not run. fnox asks for the Nano's PIN and touch on
// the terminal.
func (c *Change) encrypt(ctx context.Context) error {
	if !c.stale {
		return nil
	}
	conf, _, err := c.config()
	if err != nil {
		return err
	}
	if len(conf.Secrets) > 0 {
		if err := c.clone.FnoxPass(ctx, "reencrypt", "-p", SharedProvider, "-f"); err != nil {
			return fmt.Errorf("cannot encrypt the values of %s again: %w", SharedFile, err)
		}
	}
	c.stale = false
	return c.read()
}
