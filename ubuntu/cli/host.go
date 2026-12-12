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
// holds them all. A host whose sizes are all bytes reads no pool. Every reader of a size takes it
// from here.
func sizedHost(ctx context.Context, m effect.Machine, h values.Host) (values.Host, error) {
	if !h.HasShare() {
		return h, nil
	}
	pool, err := incus.PoolBytes(ctx, m)
	if err != nil {
		return values.Host{}, err
	}
	if err := h.Fit(pool); err != nil {
		return values.Host{}, err
	}
	return h.Sized(pool), nil
}

// placedHost loads the host's values at vars, with each left-out guest's address placed by what
// Incus holds.
// Every reader of a guest's address takes it from here, so the ACLs, the sets, the hosts files, the
// forks' reserved list and the create give one address. A list that writes each reads no Incus.
func placedHost(ctx context.Context, m effect.Machine, vars string) (values.Host, error) {
	h, err := values.LoadHost(m, vars)
	if err != nil || !slices.ContainsFunc(h.Incus.Guests, func(g values.Guest) bool { return g.Address == "" }) {
		return h, err
	}
	held, err := incus.Held(ctx, m)
	if err != nil {
		return values.Host{}, err
	}
	if h.Incus, err = h.Incus.Place(held); err != nil {
		return values.Host{}, fmt.Errorf("%s: %w", vars, err)
	}
	return h, nil
}
