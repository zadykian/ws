package daemon

import (
	"context"
	"errors"
	"maps"
	"strings"
	"time"
)

// startSlack is how long before Incus records an instance's start its devices may have bound, as
// Incus records the start once the container runs.
const startSlack = time.Minute

// bindKey names the device of the fork in the ancestor anc, for bound.
func bindKey(anc, fork string) string { return anc + "\x00" + fork }

// unbind forgets every ancestor's bind of the fork's mount, which a new mount makes stale.
func (m *mounts) unbind(fork string) {
	for k := range m.bound {
		if strings.HasSuffix(k, "\x00"+fork) {
			delete(m.bound, k)
		}
	}
}

// stale reports whether the running ancestor may have bound the fork's device before this run's
// mount, as at a boot. It then shows the empty directory, as Incus binds a disk at the start.
func (m *mounts) stale(anc Instance, name string) bool {
	made, ok := m.made[name]
	if anc.Status != "Running" || !ok {
		return false
	}
	if at, held := m.bound[bindKey(anc.Name, name)]; held && at.Equal(anc.LastUsed) {
		return false
	}
	return made.After(anc.LastUsed.Add(-startSlack))
}

// rebind removes the device and adds it again, so that the running ancestor binds the mount.
func (m *mounts) rebind(ctx context.Context, anc Instance, name string, id int) error {
	if err := m.detach(ctx, anc.Name, deviceName(id)); err != nil {
		return err
	}
	return m.add(ctx, anc, name, id)
}

// started takes again each device of the instance whose mount this run made after its start. At a
// boot, Incus may start a guest before the service mounts what it shows.
func (m *mounts) started(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return err
	}
	byName := instancesByName(all)
	anc, ok := byName[name]
	if !ok {
		return nil
	}
	var errs []error
	for _, f := range NewTree(all).Subtree(name) {
		st := ParseState(byName[f].Config)
		if _, held := anc.Devices[deviceName(st.ID)]; held && !st.Born.IsZero() && m.stale(anc, f) {
			errs = append(errs, m.rebind(ctx, anc, f, st.ID))
		}
	}
	return errors.Join(errs...)
}

// align gives each ancestor the device of each born fork below it, again where it may have bound
// it before the mount, and removes each stray.
func (m *mounts) align(ctx context.Context, all []Instance) error {
	byName := instancesByName(all)
	shown, strays := m.layout(NewTree(all))
	var errs []error
	for _, d := range shown {
		anc := byName[d.anc]
		switch {
		case !maps.Equal(anc.Devices[deviceName(d.id)], deviceKeys(d.fork)):
			errs = append(errs, m.attach(ctx, anc, d.fork, d.id))
		case m.stale(anc, d.fork):
			errs = append(errs, m.rebind(ctx, anc, d.fork, d.id))
		}
	}
	for _, d := range strays {
		errs = append(errs, m.detach(ctx, d.instance, d.dev))
	}
	return errors.Join(errs...)
}

// drift names each device that align would add or remove, as a host run's edit of a guest from an
// older read leaves. A reload's check reports them, so the run reloads and the parts reconcile.
func (m *mounts) drift(t *Tree) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	shown, strays := m.layout(t)
	var out []string
	for _, d := range shown {
		if n, _ := t.Node(d.anc); !maps.Equal(n.Devices[deviceName(d.id)], deviceKeys(d.fork)) {
			out = append(out, d.anc+" lacks "+deviceName(d.id))
		}
	}
	for _, d := range strays {
		out = append(out, d.instance+" holds "+d.dev)
	}
	return out
}

// shownDevice is the device of a born fork's root that one of its ancestors holds.
type shownDevice struct {
	anc, fork string
	id        int
}

// heldDevice is a device of the prefix that an instance holds.
type heldDevice struct{ instance, dev string }

// layout returns the device of each born fork in each of its ancestors, and each stray. A stray is
// a device of the prefix that a ws instance holds and no fork below it owns, as a gone fork's or a
// copy's. A fork whose create is in flight keeps its own, and one whose removal is in flight none.
func (m *mounts) layout(t *Tree) (shown []shownDevice, strays []heldDevice) {
	keep := map[string]bool{}
	for _, f := range t.Forks() {
		n, _ := t.Node(f)
		if m.going[f] {
			continue
		}
		for _, anc := range t.Ancestors(f) {
			keep[bindKey(anc, deviceName(n.State.ID))] = true
			if !n.State.Born.IsZero() {
				shown = append(shown, shownDevice{anc: anc, fork: f, id: n.State.ID})
			}
		}
	}
	for _, name := range t.Names() {
		n, _ := t.Node(name)
		for _, dev := range forkDevices(n.Devices) {
			if n.State.ID != 0 && !keep[bindKey(name, dev)] {
				strays = append(strays, heldDevice{instance: name, dev: dev})
			}
		}
	}
	return shown, strays
}
