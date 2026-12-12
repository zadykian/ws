package values

import (
	"fmt"
	"slices"

	"github.com/zadykian/ws/ubuntu/handles"
)

// sizes are the host's sizes that the pool holds: each guest's disk and Docker volume, then the
// registry's two datasets.
func (h Host) sizes() []Size {
	var sizes []Size
	for _, g := range h.Incus.Guests {
		sizes = append(sizes, g.Disk, g.Docker)
	}
	return append(sizes, h.Registry.Mirror, h.Registry.Cache)
}

// HasShare reports whether a size of the host is a share of the pool, which needs the pool's size.
func (h Host) HasShare() bool {
	return slices.ContainsFunc(h.sizes(), func(s Size) bool { _, ok := s.Share(); return ok })
}

// sharesCheck refuses shares that sum to over the whole pool. The parse knows no pool's size, so a
// list that mixes shares and bytes waits for Fit.
func (h Host) sharesCheck() error {
	sum := 0
	for _, s := range h.sizes() {
		n, _ := s.Share()
		sum += n
	}
	if sum > 100 {
		return fmt.Errorf("WS_INCUS_GUESTS and WS_REGISTRY give %d%% of the pool in shares: keep the sum to 100%% or under", sum)
	}
	return nil
}

// Sized returns the host with each share resolved from pool, the pool's size in bytes, as whole
// MiB. A size in bytes stays as written.
func (h Host) Sized(pool int64) Host {
	guests := slices.Clone(h.Incus.Guests)
	for i, g := range guests {
		guests[i].Disk, guests[i].Docker = g.Disk.text(pool), g.Docker.text(pool)
	}
	h.Incus.Guests = guests
	h.Registry.Mirror, h.Registry.Cache = h.Registry.Mirror.text(pool), h.Registry.Cache.text(pool)
	return h
}

// Fit refuses sizes that, resolved from pool, take more than the pool or come to no MiB: the pool
// reserves each, and ZFS takes a quota of 0 for none.
func (h Host) Fit(pool int64) error {
	var sum int64
	for _, s := range h.sizes() {
		n := s.Bytes(pool)
		if n == 0 {
			return fmt.Errorf("WS_INCUS_GUESTS or WS_REGISTRY gives %s of the pool %s's %s, which comes to less than 1 MiB: raise it", s, handles.Pool, gib(pool))
		}
		sum += n
	}
	if sum > pool {
		return fmt.Errorf("WS_INCUS_GUESTS and WS_REGISTRY take %s, over the pool %s's %s: lower a size", gib(sum), handles.Pool, gib(pool))
	}
	return nil
}

// gib says bytes in GiB to a tenth, as a refusal reads them.
func gib(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30)) }
