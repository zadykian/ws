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
)

// pushLimit bounds the read of a sum and the push of ws's binary into a fork.
const pushLimit = 2 * time.Minute

// sumScript prints the SHA-256 of the file $1, and exits 3 where there is none.
const sumScript = `test -e "$1" || exit 3; sha256sum -- "$1"`

// binaryPart keeps the host's ws in each fork that runs, as a fork copies its guest's at its create
// and a host run brings a new one. It pushes the binary alone: no value and no setup.
func binaryPart(s *Service) Part {
	var mu sync.Mutex
	locks := map[string]*sync.Mutex{}
	// push holds the fork's own lock, so that a start and a reload push into it once, and a fork
	// whose commands hang holds up no other.
	push := func(ctx context.Context, name, host string) error {
		mu.Lock()
		if locks[name] == nil {
			locks[name] = &sync.Mutex{}
		}
		lock := locks[name]
		mu.Unlock()
		lock.Lock()
		defer lock.Unlock()
		return s.pushBinary(ctx, name, host)
	}
	// A push past the boot that fails only logs, as the start went well; the next reload pushes it.
	started := func(ctx context.Context, f Fork) error {
		host, err := s.hostSum(ctx)
		if err == nil {
			err = push(ctx, f.Name, host)
		}
		if err != nil {
			s.Log(fmt.Sprintf("fork: the host's ws is not in %s: %v", f.Name, err))
		}
		return nil
	}
	// The forks take their pushes side by side, so a reload waits on the slowest alone.
	reconcile := func(ctx context.Context, tree *Tree) error {
		host, err := s.hostSum(ctx)
		if err != nil {
			return err
		}
		var wg sync.WaitGroup
		errs := make([]error, len(tree.Forks()))
		for i, name := range tree.Forks() {
			if n, _ := tree.Node(name); n.Status == "Running" {
				wg.Go(func() { errs[i] = push(ctx, name, host) })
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

// pushBinary pushes the host's ws into the fork where the fork's differs from host, its SHA-256. The
// push goes beside the file, then moves over it, so a command in the fork finds one ws whole.
func (s *Service) pushBinary(ctx context.Context, name, host string) error {
	out := &capped{max: outputCap}
	exit, errs, err := inFork(ctx, s.M, pushLimit, out, name, "sh", "-c", sumScript, "sh", update.File)
	switch {
	case err != nil:
		return err
	case exit != 0 && exit != 3:
		return fmt.Errorf("the sum of ws in %s: exit %d: %q", name, exit, bytes.TrimSpace(errs))
	}
	if sum, _, _ := strings.Cut(string(out.buf), " "); exit == 0 && sum == host {
		return nil
	}
	beside := update.File + ".ws-new"
	if _, err := incus(ctx, s.M, pushLimit, "file", "push", "--uid", "0", "--gid", "0", "--mode", "0755", update.File, name+beside); err != nil {
		return err
	}
	if exit, errs, err := inFork(ctx, s.M, pushLimit, nil, name, "mv", "-f", "--", beside, update.File); err != nil || exit != 0 {
		return fmt.Errorf("the move of ws in %s: exit %d: %q: %w", name, exit, bytes.TrimSpace(errs), err)
	}
	s.Log(fmt.Sprintf("fork: the host's ws is in %s", name))
	return nil
}
