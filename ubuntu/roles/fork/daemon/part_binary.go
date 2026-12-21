package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/update"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// pushLimit bounds the read of a sum and the push of ws's binary into a fork.
const pushLimit = 2 * time.Minute

// binaryPart keeps the host's ws in each fork that runs, as a fork copies its guest's at its create
// and a host run brings a new one. It pushes the binary alone: no value and no setup.
func binaryPart(s *Service) Part {
	// A push past the boot that fails only logs, as the start went well; the next reload pushes it.
	// A start outside the service holds no lock of the fork, so pushBinary takes one of its own.
	started := func(ctx context.Context, f Fork) error {
		host, err := s.hostSum(ctx)
		if err == nil {
			err = s.pushBinary(ctx, f.Name, host)
		}
		if err != nil {
			s.Log(fmt.Sprintf("fork: the host's ws is not in %s: %v", f.Name, err))
		}
		return nil
	}
	// The forks take their pushes side by side, so a reload waits on the slowest alone. Each push
	// holds its fork's lock, so that no start, stop or removal of the fork runs beside it.
	reconcile := func(ctx context.Context, tree *Tree) error {
		host, err := s.hostSum(ctx)
		if err != nil {
			return err
		}
		var wg sync.WaitGroup
		errs := make([]error, len(tree.Forks()))
		for i, name := range tree.Forks() {
			if n, _ := tree.Node(name); n.Status == "Running" {
				wg.Go(func() {
					unlock := s.forkLocks.Lock(name)
					defer unlock()
					errs[i] = s.pushBinary(ctx, name, host)
				})
			}
		}
		wg.Wait()
		return errors.Join(errs...)
	}
	return Part{Name: "binary", Started: started, Reconcile: reconcile}
}

// hostSum returns the SHA-256 of the host's ws.
func (s *Service) hostSum(ctx context.Context) (string, error) {
	bounded, cancel := context.WithTimeout(ctx, pushLimit)
	defer cancel()
	out, err := s.M.Run(bounded, "sha256sum", "--", update.File)
	if err != nil {
		return "", fmt.Errorf("the sum of %s: %w", update.File, err)
	}
	sum, _, _ := strings.Cut(string(out), " ")
	return sum, nil
}

// pushBinary pushes the host's ws into the fork where the fork's differs from host, its SHA-256.
// The incus role's push writes it whole, as it does a guest's, through one name beside it. So a
// push holds the fork's push lock, and one that waited finds the host's sum and pushes nothing.
func (s *Service) pushBinary(ctx context.Context, name, host string) error {
	unlock := s.pushLocks.Lock(name)
	defer unlock()
	out := &capped{max: outputCap}
	exit, errs, err := inFork(ctx, s.M, pushLimit, out, name, "sh", "-c", incusrole.SumScript, "sh", update.File)
	switch {
	case err != nil:
		return err
	case exit != 0 && exit != incusrole.Missing:
		return fmt.Errorf("the sum of ws in %s: exit %d: %q", name, exit, bytes.TrimSpace(errs))
	}
	if sum, _, _ := strings.Cut(string(out.buf), " "); exit == 0 && sum == host {
		return nil
	}
	bounded, cancel := context.WithTimeout(ctx, pushLimit)
	defer cancel()
	if err := incusrole.PushWhole(bounded, s.M, name, update.File, update.File, "0755"); err != nil {
		return err
	}
	s.Log(fmt.Sprintf("fork: the host's ws is in %s", name))
	return nil
}
