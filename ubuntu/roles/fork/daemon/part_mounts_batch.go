package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// bindMax is how many forks' roots a batch binds, and so bounds how long it holds mu.
const bindMax = 32

// batches runs step over a new list of Incus's, and again while step says that more is left. It holds
// mu over each list and its step alone, so a create or a removal that waits goes between two.
func (m *mounts) batches(ctx context.Context, step func(all []Instance) (more bool, err error)) error {
	var errs []error
	for more := true; more; {
		var err error
		more, err = m.batch(ctx, step)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *mounts) batch(ctx context.Context, step func(all []Instance) (more bool, err error)) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return false, err
	}
	return step(all)
}

// pass binds the forks' roots that the ancestors lack, a batch of one ancestor at a time. It tries
// each device once, so that it ends where one fails each time.
type pass struct {
	m *mounts
	// only is the one ancestor of the pass, or empty for each.
	only string
	// done holds the ancestors with no device left to try.
	done  map[string]bool
	tried map[shownDevice]bool
}

func (m *mounts) newPass(only string) *pass {
	return &pass{m: m, only: only, done: map[string]bool{}, tried: map[shownDevice]bool{}}
}

// next binds up to bindMax roots in the first ancestor that lacks one, and reports whether the pass
// has more to look at. The caller holds mu since the list.
func (p *pass) next(ctx context.Context, all []Instance) (more bool, err error) {
	byName := instancesByName(all)
	shown, _ := p.m.layout(NewTree(all))
	below := map[string][]shownDevice{}
	for _, d := range shown {
		if (p.only == "" || d.anc == p.only) && !p.done[d.anc] {
			below[d.anc] = append(below[d.anc], d)
		}
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(below)) {
		want, err := p.wanted(ctx, byName[name], below[name])
		errs = append(errs, err)
		delete(below, name)
		p.done[name] = len(want) <= bindMax
		if len(want) == 0 {
			continue
		}
		want = want[:min(len(want), bindMax)]
		for _, d := range want {
			p.tried[d] = true
		}
		errs = append(errs, p.m.bind(ctx, byName[name], want))
		return !p.done[name] || len(below) > 0, errors.Join(errs...)
	}
	return false, errors.Join(errs...)
}

// wanted returns the devices not yet tried that anc lacks, or that it holds and shows no root of. Where
// its mounts do not read, those that it holds count as tried, so that the pass reports that once.
func (p *pass) wanted(ctx context.Context, anc Instance, below []shownDevice) ([]shownDevice, error) {
	var want, held []shownDevice
	for _, d := range below {
		switch {
		case p.tried[d]:
		case maps.Equal(anc.Devices[deviceName(d.id)], deviceKeys(d.fork)):
			held = append(held, d)
		default:
			want = append(want, d)
		}
	}
	if len(held) == 0 {
		return want, nil
	}
	lacking, err := p.m.lacking(ctx, anc, held)
	if err != nil {
		for _, d := range held {
			p.tried[d] = true
		}
	}
	return append(want, lacking...), err
}

// bind gives anc the devices over their roots' mounts. A fork whose root does not mount keeps its
// device. One whose mount Incus took down meanwhile is bound again by itself.
func (m *mounts) bind(ctx context.Context, anc Instance, devs []shownDevice) error {
	table, err := m.mountLines(mountinfo)
	if err != nil {
		return err
	}
	var up []shownDevice
	var errs []error
	for _, d := range devs {
		if err := m.mount(ctx, table, d.fork); err != nil {
			errs = append(errs, err)
			continue
		}
		up = append(up, d)
	}
	bound, err := m.give(ctx, anc, up)
	errs = append(errs, err)
	for _, d := range up {
		fell, err := m.release(ctx, d.fork)
		errs = append(errs, err)
		if fell && slices.Contains(bound, d) {
			errs = append(errs, m.during(ctx, d.fork, func(bool) error { return m.rebind(ctx, anc, d.fork, d.id) }))
		}
	}
	return errors.Join(errs...)
}

// give takes off the devices that anc holds and adds all, by two edits, as a running instance binds a
// source only as it takes the device. Where Incus refuses either, each device goes by itself. A bad
// fork so costs its own view alone. give returns those that anc took.
func (m *mounts) give(ctx context.Context, anc Instance, devs []shownDevice) ([]shownDevice, error) {
	if len(devs) == 0 {
		return nil, nil
	}
	var held []string
	add := map[string]map[string]string{}
	for _, d := range devs {
		dev := deviceName(d.id)
		add[dev] = deviceKeys(d.fork)
		if _, ok := anc.Devices[dev]; ok {
			held = append(held, dev)
		}
	}
	// A patch that Incus refused added none, so anc then lacks each. A remove may have taken off some.
	now := Instance{Name: anc.Name}
	err := m.detach(ctx, anc.Name, held...)
	if err == nil {
		if err = patch(ctx, m.s.M, anc.Name, edit{Devices: add}); err == nil {
			return devs, nil
		}
	} else {
		var lerr error
		if now, lerr = m.again(ctx, anc.Name); lerr != nil {
			return nil, errors.Join(err, lerr)
		}
	}
	m.s.Log(fmt.Sprintf("fork: %s takes the roots of %d forks one by one, as Incus refused them together: %v", anc.Name, len(devs), err))
	var took []shownDevice
	var errs []error
	for _, d := range devs {
		if err := m.replace(ctx, now, d.fork, d.id); err != nil {
			errs = append(errs, err)
			continue
		}
		took = append(took, d)
	}
	return took, errors.Join(errs...)
}

// again lists the instance anew after a remove that failed, which may have taken off some devices.
func (m *mounts) again(ctx context.Context, name string) (Instance, error) {
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return Instance{}, err
	}
	now, ok := instancesByName(all)[name]
	if !ok {
		return Instance{}, fmt.Errorf("incus lists no instance %s after its edit", name)
	}
	return now, nil
}

// dropStrays takes the strays off each instance that holds some, up to bindMax in one edit. Where
// Incus refuses it, each goes by itself, so that a bad one keeps no other.
func (m *mounts) dropStrays(ctx context.Context, all []Instance) error {
	_, strays := m.layout(NewTree(all))
	by := map[string][]string{}
	for _, d := range strays {
		by[d.instance] = append(by[d.instance], d.dev)
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(by)) {
		for devs := range slices.Chunk(by[name], bindMax) {
			errs = append(errs, m.drop(ctx, name, devs))
		}
	}
	return errors.Join(errs...)
}

func (m *mounts) drop(ctx context.Context, instance string, devs []string) error {
	err := m.detach(ctx, instance, devs...)
	if err == nil || len(devs) == 1 {
		return err
	}
	now, lerr := m.again(ctx, instance)
	if lerr != nil {
		return errors.Join(err, lerr)
	}
	var errs []error
	for _, dev := range devs {
		if _, held := now.Devices[dev]; held {
			errs = append(errs, m.detach(ctx, instance, dev))
		}
	}
	return errors.Join(errs...)
}
