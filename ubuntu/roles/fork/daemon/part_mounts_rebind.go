package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
)

// bindKey pairs an instance with a device's name, for the set of the devices that layout keeps.
func bindKey(instance, dev string) string { return instance + "\x00" + dev }

// lacks reports whether the running instance shows no root of the fork: its init's mounts hold
// no mount of the fork's dataset at the device's path. Incus binds a disk's source as an instance
// starts, so one that started with no mount there shows the host's empty directory.
func (m *mounts) lacks(ctx context.Context, anc Instance, name string) (bool, error) {
	if anc.Status != "Running" || anc.State.PID <= 0 {
		return false, nil
	}
	dataset, err := m.dataset(ctx, name)
	if err != nil {
		return false, err
	}
	lines, err := m.mountLines(fmt.Sprintf("/proc/%d/mountinfo", anc.State.PID))
	if errors.Is(err, fs.ErrNotExist) {
		// The instance stopped since Incus listed it: its next start reports itself.
		return false, nil
	}
	shows := slices.ContainsFunc(lines, func(l mountLine) bool { return l.dir == devicePath(name) && l.source == dataset })
	return !shows, err
}

// show takes the fork's device in the instance again, over the root's mount, where it runs and
// shows no root of the fork.
func (m *mounts) show(ctx context.Context, anc Instance, name string, id int) error {
	lacks, err := m.lacks(ctx, anc, name)
	if err != nil || !lacks {
		return err
	}
	return m.during(ctx, name, func() error { return m.rebind(ctx, anc, name, id) })
}

// rebind removes the device and adds it again, so that the running ancestor binds the mount.
func (m *mounts) rebind(ctx context.Context, anc Instance, name string, id int) error {
	if err := m.detach(ctx, anc.Name, deviceName(id)); err != nil {
		return err
	}
	return m.add(ctx, anc, name, id)
}

// started takes again each device of the instance that shows no root of its fork. An instance
// starts with no mount on the host, a guest's start at a boot as a stopped fork's.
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
		if _, held := anc.Devices[deviceName(st.ID)]; held && !st.Born.IsZero() && !m.going[f] {
			errs = append(errs, m.show(ctx, anc, f, st.ID))
		}
	}
	return errors.Join(errs...)
}

// align gives each ancestor the device of each born fork below it, again where it shows no root
// of the fork, and removes each stray.
func (m *mounts) align(ctx context.Context, all []Instance) error {
	byName := instancesByName(all)
	shown, strays := m.layout(NewTree(all))
	var errs []error
	for _, d := range shown {
		anc := byName[d.anc]
		if maps.Equal(anc.Devices[deviceName(d.id)], deviceKeys(d.fork)) {
			errs = append(errs, m.show(ctx, anc, d.fork, d.id))
			continue
		}
		errs = append(errs, m.during(ctx, d.fork, func() error { return m.attach(ctx, anc, d.fork, d.id) }))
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
