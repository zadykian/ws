package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// execs counts the execs that clients hold open, by fork.
type execs struct {
	mu   sync.Mutex
	open map[string]int
}

// enter counts an exec open on the fork until the returned leave.
func (e *execs) enter(fork string) (leave func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.open == nil {
		e.open = map[string]int{}
	}
	e.open[fork]++
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.open[fork]--; e.open[fork] == 0 {
			delete(e.open, fork)
		}
	}
}

// OpenExecs is the count of the fork's execs that clients hold open.
func (s *Service) OpenExecs(fork string) int {
	s.execs.mu.Lock()
	defer s.execs.mu.Unlock()
	return s.execs.open[fork]
}

// ActiveScopes counts the live scopes of execs in the running fork. A scope lives while a process
// of it does, and goes once none is left.
func (s *Service) ActiveScopes(ctx context.Context, fork string) (int, error) {
	out, err := s.in(fork).Run(ctx, incusrole.Probe, "systemctl", "list-units", "--type=scope",
		"--state=active", "--plain", "--no-legend", "--no-pager", wire.ScopePrefix+"*")
	if err != nil {
		return 0, fmt.Errorf("systemctl list-units: %w", err)
	}
	n := 0
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(strings.TrimSpace(line), wire.ScopePrefix) {
			n++
		}
	}
	return n, nil
}

// commandsIn counts the commands of execs in the fork, by its live scopes or by the execs that
// clients hold open, whichever are more. An exec has no scope until its command starts. A stopped
// fork runs none.
func (s *Service) commandsIn(ctx context.Context, n Node) (int, error) {
	if n.Status != "Running" {
		return 0, nil
	}
	scopes, err := s.ActiveScopes(ctx, n.Name)
	if err != nil {
		return 0, err
	}
	return max(scopes, s.OpenExecs(n.Name)), nil
}

// busy is the service's Busy: a client holds an exec open on the fork, or a scope of one lives.
func (s *Service) busy(ctx context.Context, n Node) (bool, error) {
	if s.OpenExecs(n.Name) > 0 {
		return true, nil
	}
	if n.Status != "Running" {
		return false, nil
	}
	active, err := s.ActiveScopes(ctx, n.Name)
	return active > 0, err
}

// scopeUnit returns a new scope's unit, its token random, so that no command names it.
func scopeUnit() (string, error) {
	token := make([]byte, 8)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return wire.ScopePrefix + hex.EncodeToString(token), nil
}
