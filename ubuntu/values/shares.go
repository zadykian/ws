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

const (
	// maxShares is the most that the shares may sum to, in percent. ZFS keeps 1/32 of a pool, over
	// 3%, as its slop, which no reservation takes, and its metadata takes some more.
	maxShares = 96
	// slopShift is ZFS's spa_slop_shift: the slop is the pool's size over 2 to this power.
	slopShift = 5
	// poolMargin is what Fit leaves for ZFS's metadata and Incus's images beside the slop.
	poolMargin = int64(1) << 30
)

// sharesCheck refuses shares that sum to over maxShares. The parse knows no pool's size, so a list
// that mixes shares and bytes waits for Fit.
func (h Host) sharesCheck() error {
	sum := 0
	for _, s := range h.sizes() {
		n, _ := s.Share()
		sum += n
	}
	if sum > maxShares {
		return fmt.Errorf("WS_INCUS_GUESTS and WS_REGISTRY give %d%% of the pool in shares: keep the sum to %d%% or under, "+
			"as ZFS keeps the rest", sum, maxShares)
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

// Fit refuses a size that resolves from pool to no MiB, as ZFS takes a quota of 0 for none. It
// refuses sizes over what ZFS lets the pool reserve too: all but its slop and poolMargin.
func (h Host) Fit(pool int64) error {
	var sum int64
	for _, s := range h.sizes() {
		n := s.Bytes(pool)
		if n == 0 {
			return fmt.Errorf("WS_INCUS_GUESTS or WS_REGISTRY gives %s of the pool %s's %s, which comes to less than 1 MiB: raise it", s, handles.Pool, gib(pool))
		}
		sum += n
	}
	if most := pool - pool>>slopShift - poolMargin; sum > most {
		return fmt.Errorf("WS_INCUS_GUESTS and WS_REGISTRY take %s, over the %s that the pool %s's %s can reserve "+
			"once ZFS keeps its slop of 1/32 and 1 GiB: lower a size", gib(sum), gib(max(most, 0)), handles.Pool, gib(pool))
	}
	return nil
}

// gib says bytes in GiB to a tenth, as a refusal reads them.
func gib(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30)) }
