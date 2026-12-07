package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// scopePrefix names the scope of each exec in a fork, ws-run-TOKEN.scope, which holds what the
// command leaves running, a detached process too.
const scopePrefix = "ws-run-"

// scopeLimit bounds a count of a fork's scopes, which a check of the service waits on.
const scopeLimit = 30 * time.Second

// execs counts the execs that clients hold open, by fork, and holds each fork's lock of its start.
type execs struct {
	mu   sync.Mutex
	open map[string]int
	// locks holds the lock of each fork's start and its record, so that two execs start it once
	// and lose neither's directory.
	locks keyedLock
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

// ActiveScopes counts the live scopes of execs in the running fork, a line each of systemctl's
// list. A scope lives while a process of it does, and goes once none is left.
func (s *Service) ActiveScopes(ctx context.Context, fork string) (int, error) {
	out := &capped{max: outputCap}
	exit, errs, err := inFork(ctx, s.M, scopeLimit, out, fork, "systemctl", "list-units", "--type=scope",
		"--state=active", "--plain", "--no-legend", "--no-pager", scopePrefix+"*")
	if err != nil {
		return 0, err
	}
	if exit != 0 {
		return 0, fmt.Errorf("systemctl list-units in %s: exit %d: %q", fork, exit, strings.TrimSpace(string(errs)))
	}
	n := 0
	for line := range strings.Lines(string(out.buf)) {
		if strings.HasPrefix(strings.TrimSpace(line), scopePrefix) {
			n++
		}
	}
	return n, nil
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
	return scopePrefix + hex.EncodeToString(token), nil
}
