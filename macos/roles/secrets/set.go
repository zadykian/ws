package secrets

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// setTopic is the topic of set's branches.
	setTopic = "set"
	// byHandPage says how a person makes a change that no command of ws's makes.
	byHandPage = "macos/runbook.md#a-change-by-hand"
)

// Set sets inputs of fnox.toml by one change, as ws macos secrets set does.
type Set struct {
	M      effect.Machine
	Getenv func(string) string
	// Ask gives take the value of each name in turn, and stops at take's error. No value of it enters
	// its own error.
	Ask func(ctx context.Context, names []string, take func(value []byte) error) error
	Out io.Writer
	// Sleep and Now are the clock of the checks' wait: nil takes the real ones.
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time
}

// Run refuses a wrong name before it asks for a value, and a missing value before it opens the
// change. It clears each value once the run ends.
func (s Set) Run(ctx context.Context, names []string) error {
	if err := s.known(names); err != nil {
		return err
	}
	if err := needTools(s.M); err != nil {
		return err
	}
	keyFile, err := KeyFile(s.Getenv)
	if err != nil {
		return err
	}
	var given [][]byte
	defer func() {
		for _, value := range given {
			clear(value)
		}
	}()
	if err := s.Ask(ctx, names, func(value []byte) error {
		given = append(given, value)
		// fnox drops the newlines at a value's end, so newlines alone are an empty value too.
		if len(bytes.Trim(value, "\r\n")) == 0 {
			return fmt.Errorf("the value of %s is empty, so nothing is set: to turn an optional input off, take "+
				"%s", names[len(given)-1], byHandPage)
		}
		return nil
	}); err != nil {
		return err
	}
	c, err := OpenChange(ctx, s.M, s.Getenv, keyFile, "then set the value again")
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	c.Sleep, c.Now = s.Sleep, s.Now
	for i, name := range names {
		if err := c.Set(ctx, name, given[i]); err != nil {
			return err
		}
	}
	url, err := c.Land(ctx, s.Out, landingOf(names))
	if err != nil {
		return err
	}
	if url == "" {
		// An encryption is new each time, so an unchanged file took no value.
		return fmt.Errorf("fnox set left %s of %s unchanged, so nothing landed", SharedFile, c.clone.Repo.Slug())
	}
	_, _ = fmt.Fprintln(s.Out, "each host takes the change at its next hourly fetch, or at once by ws macos servers enroll NAME")
	return nil
}

// known refuses a name that no role of the tree declares, as no host would read it, and one given
// twice.
func (s Set) known(names []string) error {
	inputs, err := Inputs(s.M, path.Join(Tree, "ubuntu/roles"))
	if err != nil {
		return err
	}
	for i, name := range names {
		if !slices.Contains(inputs, name) {
			return fmt.Errorf("no role declares the input %s: give one of %s", name, strings.Join(inputs, ", "))
		}
		if slices.Contains(names[:i], name) {
			return fmt.Errorf("the input %s is given twice: give it once", name)
		}
	}
	return nil
}

// landingOf is the landing of new values of names.
func landingOf(names []string) Landing {
	title := "chore: set " + names[0]
	if len(names) > 1 {
		title = fmt.Sprintf("chore: set %d inputs", len(names))
	}
	return Landing{Topic: setTopic, Title: title, Body: "A new value of each: " + strings.Join(names, ", ") + "."}
}
