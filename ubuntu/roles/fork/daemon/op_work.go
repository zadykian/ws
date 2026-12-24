package daemon

import (
	"maps"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// workOp is work, the host's root alone: the open commands, the sem runs and the review rounds. It
// reads no tree and asks no fork, so that a fork that hangs holds up no answer.
func workOp() Operation {
	op := Handle(wire.OpWork, OnRoot, nil, func(c *Call, _ struct{}) (any, error) {
		s := c.Svc
		return wire.WorkReply{Commands: s.commands.counts(), Leases: s.sems.leases(), Rounds: s.flights.rounds()}, nil
	})
	op.needsTree = false
	return op
}

// counts returns the open execs of each fork that has any.
func (e *execs) counts() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]int{}
	maps.Copy(out, e.open)
	return out
}

// leases returns each lease, by its semaphore's name, the holders first. A dropped name's holders
// run on, so they are listed, where List leaves them out.
func (s *Semaphores) leases() []wire.Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []wire.Lease{}
	for _, name := range slices.Sorted(maps.Keys(s.byName)) {
		for _, l := range s.byName[name].holders {
			out = append(out, wire.Lease{Caller: l.caller, Semaphore: name})
		}
		for _, l := range s.byName[name].waiters {
			out = append(out, wire.Lease{Caller: l.caller, Semaphore: name, Waits: true})
		}
	}
	return out
}

// rounds returns the round of each pull request, and the one that waits behind it.
func (f *flights) rounds() []wire.Round {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []wire.Round{}
	for _, p := range f.byKey {
		for _, one := range []*flight{p.running, p.waiting} {
			if one != nil {
				out = append(out, wire.Round{PR: one.pr.String(), Guest: one.guest})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b wire.Round) int { return strings.Compare(a.PR, b.PR) })
	return out
}
