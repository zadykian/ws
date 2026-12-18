package resource

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
)

// Chain is the resources of one part of a machine, such as a guest, which settle in order: each
// plans once the one before it has applied. Out says each change that applies, as Settle does.
type Chain struct {
	Name  string
	Out   effect.Out
	Parts []Resource
}

// AtOnce settles its chains at once, each in its own order. A failed chain lets the others finish,
// and its error starts with its name.
type AtOnce []Chain

// Plan reads every chain at once, each up to its first part with a change, as Settle reads a list
// before it applies. Its one change settles the chains, and fails with each failed read's error once
// the others have ended. Plan fails where no chain has a change and a read failed.
func (a AtOnce) Plan(ctx context.Context) ([]Change, error) {
	plans := make([]chainPlan, len(a))
	var wg sync.WaitGroup
	for i, c := range a {
		wg.Go(func() { plans[i] = c.plan(ctx) })
	}
	wg.Wait()
	var errs []error
	for i, p := range plans {
		if p.first < len(a[i].Parts) {
			return []Change{settled{a, plans}}, nil
		}
		errs = append(errs, p.err)
	}
	return nil, errors.Join(errs...)
}

// chainPlan is what a chain's read found.
type chainPlan struct {
	first   int      // the first part with a change, or the count of the parts
	changes []Change // the first part's changes
	err     error    // the read's failure, after the chain's name
}

// plan reads the chain's parts in order, up to the first with a change: a later part reads only
// once that one has applied.
func (c Chain) plan(ctx context.Context) chainPlan {
	for i, part := range c.Parts {
		changes, err := part.Plan(ctx)
		if err != nil {
			return chainPlan{first: len(c.Parts), err: fmt.Errorf("%s: %w", c.Name, err)}
		}
		if len(changes) > 0 {
			return chainPlan{first: i, changes: changes}
		}
	}
	return chainPlan{first: len(c.Parts)}
}

// apply applies the first part's planned changes, as nothing before it changed. Each later part
// plans again, once the parts before it have applied. The first failure ends the chain.
func (c Chain) apply(ctx context.Context, p chainPlan) error {
	changes := p.changes
	for i := p.first; i < len(c.Parts); i++ {
		if i > p.first {
			var err error
			if changes, err = c.Parts[i].Plan(ctx); err != nil {
				return fmt.Errorf("%s: %w", c.Name, err)
			}
		}
		for _, ch := range changes {
			if err := ch.Apply(ctx); err != nil {
				return fmt.Errorf("%s: %w", c.Name, err)
			}
			c.Out.Say("%s", step.Headline(ch))
		}
	}
	return nil
}

// settled is the change of an AtOnce whose chains' plans found one.
type settled struct {
	chains AtOnce
	plans  []chainPlan
}

// String names each chain's first change, as the later ones are read only once it applies.
func (s settled) String() string {
	var heads []string
	for i, p := range s.plans {
		name := s.chains[i].Name
		if p.err != nil {
			heads = append(heads, name+": its read failed")
		}
		for _, ch := range p.changes {
			heads = append(heads, name+": "+step.Headline(ch))
		}
	}
	return "at once, from each chain's first change: " + strings.Join(heads, "; ")
}

// Apply applies each chain at once, and fails with every chain's error once each has ended.
func (s settled) Apply(ctx context.Context) error {
	errs := make([]error, len(s.chains))
	var wg sync.WaitGroup
	for i, c := range s.chains {
		if s.plans[i].err != nil {
			errs[i] = s.plans[i].err
			continue
		}
		wg.Go(func() { errs[i] = c.apply(ctx, s.plans[i]) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Outs gives each chain of an AtOnce an Out whose lines start with the chain's name. They share one
// lock over out, so that no line of one chain cuts into another's.
type Outs struct {
	mu  sync.Mutex
	out effect.Out
}

// NewOuts returns the Outs over out.
func NewOuts(out effect.Out) *Outs { return &Outs{out: out} }

// Named returns the Out of the chain name.
func (o *Outs) Named(name string) effect.Out { return named{o, name} }

type named struct {
	o    *Outs
	name string
}

func (n named) Say(format string, a ...any)    { n.print(n.o.out.Say, format, a) }
func (n named) Warn(format string, a ...any)   { n.print(n.o.out.Warn, format, a) }
func (n named) Raw(format string, a ...any)    { n.print(n.o.out.Raw, format, a) }
func (n named) ByHand(format string, a ...any) { n.print(n.o.out.ByHand, format, a) }

// Diff prints each line of the diff as a line of Raw, so that each starts with the name.
func (n named) Diff(name string, before, after []byte) {
	text := effect.Diff(name, before, after)
	if text == "" {
		return
	}
	n.o.mu.Lock()
	defer n.o.mu.Unlock()
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		n.o.out.Raw("%s: %s", n.name, line)
	}
}

func (n named) print(say func(string, ...any), format string, a []any) {
	n.o.mu.Lock()
	defer n.o.mu.Unlock()
	say("%s: %s", n.name, fmt.Sprintf(format, a...))
}
