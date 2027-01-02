package secrets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect"
)

// fnoxBin is fnox where state.fnox copies it. ws runs it by PATH, with /usr/local/bin first.
const fnoxBin = "/usr/local/bin/fnox"

// The topic of init's branches, and the titles of its pull requests: the first run's, then a later
// one's of the fleet key or of new inputs.
const (
	initTopic   = "init"
	startTitle  = "chore: set up the recipients and the inputs"
	fleetTitle  = "chore: add the fleet key"
	inputsTitle = "chore: declare the inputs of a newer release"
)

// Init sets the secrets repository up, as ws macos secrets init does. It writes the Nano's, a
// backup's and the fleet key's recipients, and declares each input of the tree's server roles,
// empty.
type Init struct {
	M      effect.Machine
	Getenv func(string) string
	// Age seals the fleet key's file to the Nano and the backup.
	Age Age
	// Out takes what init says, the backup's secret line among it. In answers once that line is kept.
	Out io.Writer
	In  io.Reader
	// NewBackup, Sleep and Now are the backup's maker and the clock of the checks' wait: nil takes
	// the real ones.
	NewBackup func() (*age.X25519Identity, error)
	Sleep     func(context.Context, time.Duration) error
	Now       func() time.Time
}

// Run sets the repository up by one change. A run that finds the three recipients and every input
// lands nothing.
func (i Init) Run(ctx context.Context) error {
	inputs, err := Inputs(i.M, path.Join(Tree, "ubuntu/roles"))
	if err != nil {
		return err
	}
	if err := needTools(i.M); err != nil {
		return err
	}
	keyFile, err := KeyFile(i.Getenv)
	if err != nil {
		return err
	}
	c, err := OpenChange(ctx, i.M, i.Getenv, keyFile,
		"then run init again, which makes a new backup where its first pull request was closed")
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	c.Sleep, c.Now = i.Sleep, i.Now
	repo := c.clone.Repo
	conf, found, err := c.config()
	if err != nil {
		return err
	}
	if lack := lackedLabels(conf); found && len(lack) > 0 {
		return fmt.Errorf("%s of %s has no recipient %s in [providers.%s.recipients]: init adds none to a "+
			"started file, as a new recipient needs every value encrypted again", SharedFile, repo.Slug(),
			strings.Join(lack, " or "), SharedProvider)
	}
	// A fleet.age without the recipient opens nothing, and a new one replaces it.
	hasFleet := conf.Recipients[FleetLabel] != ""
	if hasFleet {
		if err := c.holdsFleet(); err != nil {
			return err
		}
	}
	slot, err := NanoIdentity(ctx, i.M, i.Out, conf.Recipients[NanoLabel])
	if err != nil {
		return err
	}
	if err := i.keepStub(ctx, slot, keyFile); err != nil {
		return err
	}
	var backup *age.X25519Identity
	switch {
	case !found:
		if backup, err = i.start(c, slot); err != nil {
			return err
		}
	case !hasFleet:
		if _, err := c.NewFleet(i.Age); err != nil {
			return err
		}
	}
	var added []string
	for _, name := range inputs {
		if slices.Contains(conf.Secrets, name) {
			continue
		}
		if err := c.Declare(ctx, name); err != nil {
			return err
		}
		added = append(added, name)
	}
	if found && hasFleet && len(added) == 0 {
		_, _ = fmt.Fprintf(i.Out, "%s holds the three recipients and every input: nothing to land\n", repo.Slug())
		return nil
	}
	if backup != nil {
		if err := i.showBackup(ctx, backup); err != nil {
			return err
		}
	}
	l := Landing{Topic: initTopic, Title: inputsTitle}
	if len(added) > 0 {
		l.Body = "The inputs that a newer release of ws declares, each empty: " + strings.Join(added, ", ") + "."
	}
	switch {
	case !found:
		l.Title, l.Body = startTitle, "The recipients nano, backup and fleet, and the inputs, each empty."
	case !hasFleet:
		l.Title = fleetTitle
		l.Body = strings.TrimSpace("The recipient fleet, whose identity " + FleetFile + " holds, sealed to nano and " +
			"backup alone. Every value is encrypted again. " + l.Body)
	}
	url, err := c.Land(ctx, i.Out, l)
	if err == nil && url == "" {
		// fnox wrote the inputs elsewhere, so the repository would lack them.
		return fmt.Errorf("fnox set left %s of %s unchanged, so nothing landed: %s stay undeclared", SharedFile,
			repo.Slug(), strings.Join(added, ", "))
	}
	return err
}

// needTools refuses a Mac without fnox or the plugin, by which fnox encrypts to the Nano.
func needTools(m effect.Machine) error {
	for _, tool := range []string{fnoxBin, Plugin, tagPlugin} {
		if _, err := m.Stat(tool); err != nil {
			return fmt.Errorf("no %s: run ws macos setup first", tool)
		}
	}
	return nil
}

// lackedLabels are the labels of the Nano's and the backup's recipients that conf lacks.
func lackedLabels(conf Config) []string {
	var lack []string
	for _, label := range []string{NanoLabel, BackupLabel} {
		if _, ok := conf.Recipients[label]; !ok {
			lack = append(lack, label)
		}
	}
	return lack
}

// keepStub keeps the stub of the Nano's slot in fnox's key file, so that fnox finds the Nano.
func (i Init) keepStub(ctx context.Context, slot Slot, keyFile string) error {
	stub, err := Stub(ctx, i.M, slot.Slot)
	if err != nil {
		return err
	}
	wrote, err := KeepStub(i.M, keyFile, stub)
	if wrote {
		_, _ = fmt.Fprintf(i.Out, "kept the stub of the Nano's slot %d in %s\n", slot.Slot, keyFile)
	}
	return err
}

// start makes the backup key, and starts fnox.toml with its recipient, the Nano's and a new fleet
// key's. The backup's secret stays in memory until showBackup prints it.
func (i Init) start(c *Change, slot Slot) (*age.X25519Identity, error) {
	newBackup := i.NewBackup
	if newBackup == nil {
		newBackup = age.GenerateX25519Identity
	}
	backup, err := newBackup()
	if err != nil {
		return nil, fmt.Errorf("cannot make the backup key: %w", err)
	}
	return backup, c.Start(i.Age, slot.Recipient, backup.Recipient().String())
}

// showBackup prints the backup's secret line once, and waits for the user to keep it. It comes
// before the push: a merged fnox.toml whose backup was never shown would have none. ctx's end stops
// the wait, as a Ctrl-C reaches ws as ctx's end alone.
func (i Init) showBackup(ctx context.Context, backup *age.X25519Identity) error {
	_, _ = fmt.Fprintf(i.Out, "\nThe backup key opens every value where the Nano is lost. ws prints its secret line "+
		"this once and writes it nowhere: keep it on paper or in a password manager.\n\n%s\n\n"+
		"Press Enter once it is kept, to land the change, or Ctrl-C to stop with nothing landed.\n", backup)
	// The read stays blocked past ctx's end, until the process ends.
	answered := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(i.In).ReadString('\n')
		answered <- err
	}()
	var err error
	select {
	case err = <-answered:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		return errors.New("init stopped before the backup's line was kept: nothing landed, and the next " +
			"run makes a new backup")
	}
	return nil
}
