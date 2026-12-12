package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// sizedHost returns h with each share of the pool resolved from the pool's size, once the pool
// can reserve them all. Sizes in bytes are checked against the pool too. Every reader of a size
// takes it from here.
func sizedHost(ctx context.Context, m effect.Machine, h values.Host) (values.Host, error) {
	pool, err := incus.PoolBytes(ctx, m)
	if err != nil {
		return values.Host{}, err
	}
	if err := h.Fit(pool); err != nil {
		return values.Host{}, err
	}
	return h.Sized(pool), nil
}

// placedHost loads the host's values, with each left-out guest's address placed by what Incus
// holds.
func placedHost(ctx context.Context, m effect.Machine) (values.Host, error) {
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		return h, err
	}
	return place(ctx, m, hostVars, h)
}

// place returns h, loaded from vars, with each left-out guest's address placed. Every reader of a
// guest's address takes it from here, so the ACLs, the sets, the hosts files, the forks' reserved
// list and the create give one address. A list that writes each reads no Incus.
func place(ctx context.Context, m effect.Machine, vars string, h values.Host) (values.Host, error) {
	if !slices.ContainsFunc(h.Incus.Guests, func(g values.Guest) bool { return g.Address == "" }) {
		return h, nil
	}
	held, err := incus.Held(ctx, m)
	if err != nil {
		return values.Host{}, fmt.Errorf("reading the guests' addresses from Incus: %w: mend Incus, "+
			"or write each guest's address in WS_INCUS_GUESTS of %s", err, vars)
	}
	if h.Incus, err = h.Incus.Place(held); err != nil {
		return values.Host{}, fmt.Errorf("%s: %w", vars, err)
	}
	return h, nil
}

// unitsHost loads the host's values at vars for its units, whose templates that read a guest's
// address take Placed. So a unit that reads none runs while Incus does not answer.
func unitsHost(ctx context.Context, m effect.Machine, vars string) (values.Host, error) {
	h, err := values.LoadHost(m, vars)
	if err != nil {
		return h, err
	}
	return h.WithPlacer(func() (values.Host, error) { return place(ctx, m, vars, h) }), nil
}
