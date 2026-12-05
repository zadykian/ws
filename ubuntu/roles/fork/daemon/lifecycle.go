package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/zadykian/ws/ubuntu/handles"
)

// Fork is a fork as the lifecycle's hooks see it.
type Fork struct {
	Name   string
	ID     int
	Parent string
	// Label is its --name, Born the time of its create, and Dir the directory that the create names.
	Label string
	Born  time.Time
	Dir   string
}

// CopyPlan is what incus copy takes beyond the parent and the fork's name. A config key with an
// empty value drops the key that the copy took. A device's keys are laid over the copied device.
type CopyPlan struct {
	// Parent is the instance that the fork is made from, as the tree read it.
	Parent  Node
	Config  map[string]string
	Devices map[string]map[string]string
}

// Set lays key=value over the copied device dev.
func (p *CopyPlan) Set(dev, key, value string) {
	if p.Devices[dev] == nil {
		p.Devices[dev] = map[string]string{}
	}
	p.Devices[dev][key] = value
}

// args returns the arguments of incus copy, each key in order. --instance-only takes no snapshot of
// the parent's, so ZFS clones the parent's root and copies nothing.
func (p *CopyPlan) args(name string) []string {
	args := []string{"copy", p.Parent.Name, name, "--instance-only", "-p", handles.ForkProfile}
	for _, k := range slices.Sorted(maps.Keys(p.Config)) {
		args = append(args, "-c", k+"="+p.Config[k])
	}
	for _, dev := range slices.Sorted(maps.Keys(p.Devices)) {
		for _, k := range slices.Sorted(maps.Keys(p.Devices[dev])) {
			args = append(args, "-d", dev+","+k+"="+p.Devices[dev][k])
		}
	}
	return args
}

// Part is one issue's share of a fork's lifecycle, in a file of its own. Copy may act before the
// copy, and lays its keys on the plan. Each hook is optional.
type Part struct {
	Name                         string
	Copy                         func(context.Context, *CopyPlan, Fork) error
	Created, Started, Stopped    func(context.Context, Fork) error
	Starting, Stopping, Removing func(context.Context, Fork) error
	Removed                      func(context.Context, Fork) error
	// Reconcile brings what the part keeps of the forks in line with the tree. It runs at the start,
	// at a reload, and as Incus's events stream again, so that no missed start or stop stays.
	Reconcile func(context.Context, *Tree) error
	// InstanceStarted runs as Incus reports the start of any instance, a listed guest's too, by
	// whoever made it. It takes the instance's name.
	InstanceStarted func(context.Context, string) error
	// Drift names what the part keeps out of line with the tree, which a reload's check reports. A
	// host run's edit of a guest from an older read so leads its own reload to mend it.
	Drift func(*Tree) []string
}

// hook is one hook of a part, which a phase runs.
type hook func(Part) func(context.Context, Fork) error

// runHooks runs the hook of each part, in order or in reverse, and stops at the first that fails.
func runHooks(ctx context.Context, parts []Part, h hook, reverse bool, f Fork) error {
	if reverse {
		parts = slices.Clone(parts)
		slices.Reverse(parts)
	}
	for _, p := range parts {
		if run := h(p); run != nil {
			if err := run(ctx, f); err != nil {
				return fmt.Errorf("%s of the fork %s: %w", p.Name, f.Name, err)
			}
		}
	}
	return nil
}

// undoLimit bounds the undo of a failed create, which runs where the call's context ended too.
const undoLimit = 5 * time.Minute

// Copy makes the fork f of parent: the parts' Copy hooks, incus copy, its directory and listener,
// then the parts' Created hooks, and its birth last. It leaves the fork stopped. A failure undoes
// what ran, so a failed fork leaves no instance, volume, directory or listener.
func (s *Service) Copy(ctx context.Context, parent Node, f Fork) error {
	plan := &CopyPlan{Parent: parent, Config: map[string]string{}, Devices: map[string]map[string]string{}}
	var ran []Part
	err := func() error {
		for _, p := range s.Parts {
			if p.Copy != nil {
				if err := p.Copy(ctx, plan, f); err != nil {
					return fmt.Errorf("%s of the fork %s: %w", p.Name, f.Name, err)
				}
			}
			// A part whose Copy failed made nothing, so its undo would remove what another made.
			ran = append(ran, p)
		}
		if _, err := incus(ctx, s.M, copyLimit, plan.args(f.Name)...); err != nil {
			return err
		}
		if err := s.idHeldAlone(ctx, f); err != nil {
			return err
		}
		if err := s.listen(f); err != nil {
			return err
		}
		if err := runHooks(ctx, s.Parts, func(p Part) func(context.Context, Fork) error { return p.Created }, false, f); err != nil {
			return err
		}
		_, err := incus(ctx, s.M, editLimit, "config", "set", f.Name, KeyBorn+"="+f.Born.UTC().Format(time.RFC3339))
		return err
	}()
	if err != nil {
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoLimit)
		defer cancel()
		if uerr := s.drop(undo, ran, f); uerr != nil {
			s.Log(fmt.Sprintf("fork: the failed fork %s is not wholly undone: %v", f.Name, uerr))
		}
	}
	return err
}

// mend removes each fork that has no birth: its create stopped halfway, as the service did, so
// its Created hooks may not have run. It runs at the start, when no create is in flight, and
// returns the tree that it leaves.
func (s *Service) mend(ctx context.Context) (*Tree, error) {
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return nil, err
	}
	removed := false
	for _, name := range tree.Forks() {
		n, _ := tree.Node(name)
		if !n.State.Born.IsZero() {
			continue
		}
		undo, cancel := context.WithTimeout(ctx, undoLimit)
		err := s.drop(undo, s.Parts, Fork{Name: name, ID: n.State.ID, Parent: n.State.Parent, Label: n.State.Label})
		cancel()
		if err != nil {
			s.Log(fmt.Sprintf("fork: the fork %s, whose create stopped halfway, is not wholly removed: %v", name, err))
			continue
		}
		s.Log(fmt.Sprintf("fork: removed %s, whose create stopped halfway", name))
		removed = true
	}
	if !removed {
		return tree, nil
	}
	s.reader.Invalidate()
	return s.reader.Tree(ctx)
}

// idHeldAlone fails where another instance holds the fork's id, which a guest's launch may take
// while the copy runs.
func (s *Service) idHeldAlone(ctx context.Context, f Fork) error {
	s.reader.Invalidate()
	all, err := Instances(ctx, s.M)
	if err != nil {
		return err
	}
	for _, i := range all {
		if i.Name != f.Name && ParseState(i.Config).ID == f.ID {
			return fmt.Errorf("the id %d of the fork %s went to %s during the copy", f.ID, f.Name, i.Name)
		}
	}
	return nil
}

// Start starts the fork and waits for its boot: the parts' Starting hooks, incus start, then their
// Started hooks. Incus's event of the start then runs no hook again.
func (s *Service) Start(ctx context.Context, f Fork) (err error) {
	s.events.begin(f.Name, true)
	defer s.events.end(f.Name, &err)
	if err := runHooks(ctx, s.Parts, func(p Part) func(context.Context, Fork) error { return p.Starting }, true, f); err != nil {
		return err
	}
	if _, err := incus(ctx, s.M, startLimit, "start", f.Name); err != nil {
		return err
	}
	s.reader.Invalidate()
	if err := waitReady(ctx, s.M, f.Name); err != nil {
		return err
	}
	return runHooks(ctx, s.Parts, func(p Part) func(context.Context, Fork) error { return p.Started }, false, f)
}

// Stop stops the fork: the parts' Stopping hooks, incus stop, then their Stopped hooks. Incus's
// event of the stop then runs no hook again.
func (s *Service) Stop(ctx context.Context, f Fork) (err error) {
	s.events.begin(f.Name, false)
	defer s.events.end(f.Name, &err)
	if err := runHooks(ctx, s.Parts, func(p Part) func(context.Context, Fork) error { return p.Stopping }, true, f); err != nil {
		return err
	}
	if _, err := incus(ctx, s.M, stopLimit, "stop", f.Name); err != nil {
		return err
	}
	s.reader.Invalidate()
	// The stamp is the service's alone: a stop outside leaves the kept answer older than the start.
	if err := s.stamp(ctx, f.Name, KeyStopped); err != nil {
		s.Log(fmt.Sprintf("fork: the stop of %s is not stamped: %v", f.Name, err))
	}
	return runHooks(ctx, s.Parts, func(p Part) func(context.Context, Fork) error { return p.Stopped }, false, f)
}

// Remove removes the fork: it stops it where it runs, then drops it with each part's share. Its
// stop keeps no guard's answer, as the fork goes.
func (s *Service) Remove(ctx context.Context, f Fork, running bool) error {
	ctx = inRemoval(ctx)
	if running {
		if err := s.Stop(ctx, f); err != nil {
			return err
		}
	}
	return s.drop(ctx, s.Parts, f)
}

// drop runs the Removing hooks of parts, deletes the instance where Incus holds it, closes the
// listener and removes the directory, then runs the Removed hooks. Each step runs where one before
// it failed, so that a failed create leaves the least, and the errors are joined. Where another
// instance holds the fork's name, it touches nothing of that name.
func (s *Service) drop(ctx context.Context, parts []Part, f Fork) error {
	held, err := s.heldAs(ctx, f)
	if err != nil {
		return err
	}
	errs := []error{runHooks(ctx, parts, func(p Part) func(context.Context, Fork) error { return p.Removing }, true, f)}
	s.life.RLock()
	if held {
		s.reader.Invalidate()
		if _, err := incus(ctx, s.M, deleteLimit, "delete", "--force", f.Name); err != nil {
			errs = append(errs, err)
		} else {
			s.creating.gone(f.Name)
		}
	}
	s.mu.Lock()
	s.detach(f.Name)
	s.mu.Unlock()
	if _, err := s.M.Run(ctx, "rm", "-rf", "--", filepath.Join(s.Dir, f.Name)); err != nil {
		errs = append(errs, fmt.Errorf("remove the directory of the fork %s: %w", f.Name, err))
	}
	s.life.RUnlock()
	errs = append(errs, runHooks(ctx, parts, func(p Part) func(context.Context, Fork) error { return p.Removed }, true, f))
	return errors.Join(errs...)
}

// heldAs reports whether Incus holds the fork f, by its name, id and parent. It fails where another
// instance holds the name, as a guest that a host's run launched during the copy would.
func (s *Service) heldAs(ctx context.Context, f Fork) (bool, error) {
	all, err := Instances(ctx, s.M)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(all, func(i Instance) bool { return i.Name == f.Name })
	if i < 0 {
		return false, nil
	}
	if st := ParseState(all[i].Config); st.ID != f.ID || st.Parent != f.Parent {
		return false, fmt.Errorf("the instance %s is not the fork that ws made, so ws removes nothing of it", f.Name)
	}
	return true, nil
}

// listen makes the fork's directory and opens its listener, before its first start. A reload may
// have opened one since the copy: the new one replaces it.
func (s *Service) listen(f Fork) error {
	s.life.RLock()
	defer s.life.RUnlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureDir(f.Name, Node{State: State{ID: f.ID, Parent: f.Parent}}); err != nil {
		return err
	}
	top := f.Parent
	if a, ok := s.attached[f.Parent]; ok {
		top = a.top
	}
	s.detach(f.Name)
	return s.attach(f.Name, top)
}
