// Package guestremoval removes a guest that WS_INCUS_GUESTS leaves out, with all that it leaves on
// the host. A rerun after a failure or a cut is the same walk with the guest gone.
package guestremoval

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/guestsockets"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
)

// Host is the host that a guest is removed from.
type Host struct {
	M     effect.Machine
	U     effect.Units
	Forks Forks
}

// Removal is one guest's removal: the guest, and what of its rows is left on the host.
type Removal struct {
	// Held says that Incus still holds the guest.
	Held bool

	host  Host
	name  string
	forks subtree
	left  []row
}

// part names the rows that a later row waits for.
type part string

const (
	forkPart   part = "forks"
	socketPart part = "sockets"
	dirPart    part = "directory"
)

// row is one of what a guest leaves.
type row struct {
	// what names it to a person.
	what string
	// data says that it holds the guest's data, so that the question names it.
	data bool
	// part is the row's own, and waits the one that must be gone before the row goes.
	part, waits part
	left        func() (bool, error)
	remove      func(ctx context.Context, say func(string)) error
}

// Read reads what is left of the guest name, whose name is of a guest's form. held are Incus's
// instances, where one of the name is a guest of ws's.
func (h Host) Read(ctx context.Context, held []incus.Instance, name string) (Removal, error) {
	r := Removal{Held: incus.IsGuest(held, name), host: h, name: name}
	var err error
	if r.forks, err = subtreeOf(ctx, h.Forks, held, name); err != nil {
		return r, err
	}
	vols, err := incus.CustomVolumes(ctx, h.M)
	if err != nil {
		return r, err
	}
	for _, w := range r.rows(vols) {
		left, err := w.left()
		if err != nil {
			return r, fmt.Errorf("%s: %w", w.what, err)
		}
		if left {
			r.left = append(r.left, w)
		}
	}
	return r, nil
}

// rows are all that a guest leaves, in the order of their removal. vols are the pool's volumes.
func (r Removal) rows(vols []string) []row {
	m, name := r.host.M, r.name
	rows := []row{{
		what: "its forks", part: forkPart,
		// The guest may make a fork as its forks go, and that one would outlive it.
		left:   func() (bool, error) { return r.Held || len(r.forks.all) > 0, nil },
		remove: r.removeForks,
	}}
	for _, v := range incus.GuestVolumes() {
		vol, w := v.Name(name), row{data: true}
		w.what = "its " + v.Words + " " + vol
		if v.Shared {
			w.waits = forkPart
		}
		w.left = func() (bool, error) { return slices.Contains(vols, vol), nil }
		w.remove = done("deleted "+w.what, func(ctx context.Context) error { return incus.DeleteVolume(ctx, m, vol) })
		rows = append(rows, w)
	}
	for _, s := range []struct {
		words   string
		sockets guestsockets.Prefix
	}{{"agent's", sshagent.Sockets}, {"apt cache's", aptcache.Sockets}} {
		what := "its " + s.words + " socket " + s.sockets.Socket(name)
		rows = append(rows, row{
			what: what, part: socketPart,
			left:   func() (bool, error) { return s.sockets.Left(m, name) },
			remove: done("stopped and disabled "+what, func(ctx context.Context) error { return s.sockets.Stop(ctx, r.host.U, name) }),
		})
	}
	// The sockets listen in the directory. The agent's key stays, as GitHub knows it.
	dir := "its directory " + incus.GuestDir{Name: name}.Path()
	return append(rows, row{
		what: dir, part: dirPart, waits: socketPart,
		left:   func() (bool, error) { return incus.DirLeft(m, name) },
		remove: done("deleted "+dir+" and its line of "+incus.DirsConf, func(ctx context.Context) error { return incus.RemoveDir(ctx, m, name) }),
	})
}

// done is a removal that says line once remove ends well.
func done(line string, remove func(context.Context) error) func(context.Context, func(string)) error {
	return func(ctx context.Context, say func(string)) error {
		if err := remove(ctx); err != nil {
			return err
		}
		say(line)
		return nil
	}
}

// None says that nothing is left of the guest.
func (r Removal) None() bool { return len(r.left) == 0 }

// Data names all that is left and holds data, for the question before Run. The rest goes unasked.
func (r Removal) Data() []string {
	var data []string
	if r.Held {
		// No read of the repositories: a guest has no birth to compare with, so each old commit that
		// no remote holds would count, and the question would always warn.
		data = append(data, "its disk, with each repository on it, pushed or not", "its snapshots")
	}
	for _, w := range r.left {
		if w.data {
			data = append(data, w.what)
		}
	}
	// The forks come last, as their words run on to the work that they hold.
	if len(r.forks.all) > 0 {
		data = append(data, r.forks.String())
	}
	return data
}

// Run removes the guest, then each row left, and gives say a line for each. A failure before the
// guest is deleted keeps it, so that no fork outlives it. One after that ends no row but those that
// wait for it. Each error names the rerun, as a delete that fails may have taken the guest.
func (r Removal) Run(ctx context.Context, say, warn func(string)) error {
	again := "Run ws ubuntu host guests remove " + r.name + " again, which removes the rest"
	if r.Held {
		if err := r.removeForks(ctx, say); err != nil {
			return fmt.Errorf("%w, so the guest stays. %s", err, again)
		}
		if err := incus.Remove(ctx, r.host.M, r.name); err != nil {
			return fmt.Errorf("delete the guest %s: %w. %s", r.name, err, again)
		}
		say("deleted the guest " + r.name)
	}
	stays := map[part]bool{}
	var errs []error
	for _, w := range r.left {
		var err error
		if w.waits != "" && stays[w.waits] {
			err = fmt.Errorf("its %s go first", w.waits)
		} else {
			err = w.remove(ctx, say)
		}
		if err != nil {
			stays[w.part] = true
			errs = append(errs, fmt.Errorf("%s: %w", w.what, err))
		}
	}
	// A service that is down holds no listener of the guest, and attaches from the directories at its
	// start, so its refusal is a warning.
	if !stays[dirPart] {
		if err := r.host.Forks.Reload(ctx); err != nil {
			warn(fmt.Sprintf("the fork service did not drop the guest's listener: %v", err))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("the guest %s is deleted, but not all that it left. %s:\n%w", r.name, again, errors.Join(errs...))
}
