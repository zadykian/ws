package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// runStopped runs each part's Stopped hook past a failure, and joins the errors. Each frees its own
// share of the stopped fork, so one that fails keeps no other's: the address that another start
// counts as held.
func runStopped(ctx context.Context, parts []Part, f Fork) error {
	var errs []error
	for _, p := range parts {
		if p.Stopped == nil {
			continue
		}
		if err := p.Stopped(ctx, f); err != nil {
			errs = append(errs, fmt.Errorf("%s of the fork %s: %w", p.Name, f.Name, err))
		}
	}
	return errors.Join(errs...)
}

// unstart runs the parts' Stopped hooks where a failed start left the fork stopped, as its Starting
// hooks gave it an address. A fork that runs keeps its own, and one whose state does not read too.
func (s *Service) unstart(ctx context.Context, f Fork) {
	ctx = context.WithoutCancel(ctx)
	all, err := Instances(ctx, s.M)
	if err == nil {
		if at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == f.Name }); at < 0 || all[at].Status == "Running" {
			return
		}
		err = runStopped(ctx, s.Parts, f)
	}
	if err != nil {
		s.Log(fmt.Sprintf("fork: the failed start of %s keeps what it gave: %v", f.Name, err))
	}
}
