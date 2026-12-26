package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Stop checks the running fork, stops it and keeps the guard's answer on it, so that a stopped
// fork's work reads with no boot.
func (s *Service) Stop(ctx context.Context, f Fork) error {
	return s.bringDown(ctx, f, func() Guard { return s.answer(ctx, f.Name) })
}

// bringDown asks answer, where given, then runs incus stop, forced past stopGrace. One write
// then sets the answer and the stop's time. A stop or a write that failed sets neither, so an older
// answer, which predates the fork's last start, reads as unchecked.
func (s *Service) bringDown(ctx context.Context, f Fork, answer func() Guard) (err error) {
	s.events.begin(f.Name, false)
	defer s.events.end(f.Name, &err)
	set := []string{"config", "set", f.Name}
	if answer != nil {
		text, err := json.Marshal(answer())
		if err != nil {
			return err
		}
		set = append(set, KeyGuard+"="+string(text))
	}
	if err := s.halt(ctx, f.Name); err != nil {
		return err
	}
	set = append(set, KeyStopped+"="+s.Now().UTC().Format(time.RFC3339Nano))
	if _, err := incus(ctx, s.M, editLimit, set...); err != nil {
		s.Log(fmt.Sprintf("fork: %s is stopped, but its stop is not written, so it reads as unchecked: %v", f.Name, err))
	}
	return nil
}

// answer is the guard's answer of the running fork, unchecked where no tree or no fork reads.
func (s *Service) answer(ctx context.Context, name string) Guard {
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return unchecked(s.Now().UTC(), err.Error())
	}
	n, ok := tree.Node(name)
	if !ok {
		return unchecked(s.Now().UTC(), "the fork is gone from Incus")
	}
	return s.check(ctx, n)
}

// Remove removes the fork: it stops it where it runs, then drops it with each part's share. Its
// stop keeps no guard's answer, as the fork goes. A stop that failed leaves the drop to it. On a
// full pool incus stop stops the fork, then fails as it clears the ownership. The drop's incus
// delete --force stops one that still runs, and only a failed drop fails the removal (#2546).
func (s *Service) Remove(ctx context.Context, f Fork, running bool) error {
	var stopErr error
	if running {
		stopErr = s.bringDown(ctx, f, nil)
	}
	if err := s.drop(ctx, s.Parts, f); err != nil {
		return errors.Join(stopErr, err)
	}
	if stopErr != nil {
		s.Log(fmt.Sprintf("fork: %s is removed, though its stop failed: %v", f.Name, stopErr))
	}
	return nil
}
