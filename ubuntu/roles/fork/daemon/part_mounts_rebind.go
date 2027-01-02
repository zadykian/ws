package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strings"

	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// bindKey pairs an instance with a device's name, for the set of the devices that layout keeps.
func bindKey(instance, dev string) string { return instance + "\x00" + dev }

// seenRoots keeps, for a pass, what each instance shows of the forks' roots: its mounts below
// /forks, by point and source. nil stands for one that does not run or whose read failed.
type seenRoots map[string]map[string]bool

// lacks reports whether the running instance shows no root of the fork: its init's mounts hold
// no mount of the fork's dataset at the device's path. Incus binds a disk's source as an instance
// starts, so one that started with no mount there shows the host's empty directory.
func (m *mounts) lacks(ctx context.Context, seen seenRoots, anc Instance, name string) (bool, error) {
	roots, err := m.roots(ctx, seen, anc)
	if roots == nil {
		return false, err
	}
	dataset, err := m.dataset(ctx, name)
	if err != nil {
		return false, err
	}
	return !roots[devicePath(name)+"\x00"+dataset], nil
}

// roots reads what the instance shows into seen. The guest writes its table, so a pass reads it
// once, and reports a failed read once.
func (m *mounts) roots(ctx context.Context, seen seenRoots, anc Instance) (map[string]bool, error) {
	if roots, ok := seen[anc.Name]; ok || anc.Status != "Running" {
		return roots, nil
	}
	seen[anc.Name] = nil
	init, err := initOf(ctx, m.s.M, anc.Name)
	// An instance that stopped since Incus listed it, or that stops now, has no init, or its table is
	// gone: its next start reports itself.
	if errors.Is(err, incusrole.ErrPartial) || err == nil && init <= 0 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the init of %s: %w", anc.Name, err)
	}
	lines, err := m.mountLines(fmt.Sprintf("/proc/%d/mountinfo", init))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the mounts of %s: %w", anc.Name, err)
	}
	roots := map[string]bool{}
	for _, l := range lines {
		if strings.HasPrefix(l.Point, devicePath("")) {
			roots[l.Point+"\x00"+l.Source] = true
		}
	}
	seen[anc.Name] = roots
	return roots, nil
}

// show takes the fork's device in the instance again, over the root's mount, where it runs and
// shows no root of the fork.
func (m *mounts) show(ctx context.Context, seen seenRoots, anc Instance, name string, id int) error {
	lacks, err := m.lacks(ctx, seen, anc, name)
	if err != nil || !lacks {
		return err
	}
	return m.during(ctx, name, func(bool) error { return m.rebind(ctx, anc, name, id) })
}

// rebind removes the device and adds it again, so that the running ancestor binds the mount.
func (m *mounts) rebind(ctx context.Context, anc Instance, name string, id int) error {
	if err := m.detach(ctx, anc.Name, deviceName(id)); err != nil {
		return err
	}
	return m.add(ctx, anc, name, id)
}

// retake attaches the device at a give's first run. A run again rebinds it, as the device that
// the first added may bind the empty rootfs.
func (m *mounts) retake(ctx context.Context, again bool, anc Instance, name string, id int) error {
	if again {
		return m.rebind(ctx, anc, name, id)
	}
	return m.attach(ctx, anc, name, id)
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
	seen := seenRoots{}
	var errs []error
	for _, f := range NewTree(all).Subtree(name) {
		st := ParseState(byName[f].Config)
		if _, held := anc.Devices[deviceName(st.ID)]; held && !st.Born.IsZero() && !m.going[f] {
			errs = append(errs, m.show(ctx, seen, anc, f, st.ID))
		}
	}
	return errors.Join(errs...)
}

// forkStarted shows the roots of the fork's forks before the service's start returns, so that the
// exec's command finds them. A failure fails no start, as the start's event tries again.
func (m *mounts) forkStarted(ctx context.Context, f Fork) error {
	if err := m.started(ctx, f.Name); err != nil {
		m.s.Log(fmt.Sprintf("fork: mounts, as %s started: %v", f.Name, err))
	}
	return nil
}

// align gives each ancestor the device of each born fork below it, again where it shows no root
// of the fork, and removes each stray.
func (m *mounts) align(ctx context.Context, all []Instance) error {
	byName := instancesByName(all)
	shown, strays := m.layout(NewTree(all))
	seen := seenRoots{}
	var errs []error
	for _, d := range shown {
		anc := byName[d.anc]
		if maps.Equal(anc.Devices[deviceName(d.id)], deviceKeys(d.fork)) {
			errs = append(errs, m.show(ctx, seen, anc, d.fork, d.id))
			continue
		}
		errs = append(errs, m.during(ctx, d.fork, func(again bool) error { return m.retake(ctx, again, anc, d.fork, d.id) }))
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
