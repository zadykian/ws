package cli

import (
	"context"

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
