package signoz

import (
	"context"
	"fmt"
)

// rootFS is what statfs says of the filesystem that holds the image, which is the root's.
type rootFS struct {
	total, avail int64
}

// root reads the statfs of /var/lib/ws, or of the nearest directory above it that exists.
func (vol volume) root(ctx context.Context) (rootFS, error) {
	at := "/var/lib/ws"
	if _, err := vol.m.Stat(at); err != nil {
		at = "/var/lib"
	}
	out, err := vol.m.RunRoot(ctx, "stat", "-f", "-c", "%S %b %a", at)
	if err != nil {
		return rootFS{}, err
	}
	var each, blocks, avail int64
	if _, err := fmt.Sscan(string(out), &each, &blocks, &avail); err != nil {
		return rootFS{}, fmt.Errorf("stat -f %s: %w", at, err)
	}
	return rootFS{total: each * blocks, avail: each * avail}, nil
}

// fits refuses a take of the root's blocks that would leave it under rootMarginPercent free. It
// names the largest volume that fits, as a size for WS_SIGNOZ_STORAGE_CAP_GIB, where the image
// holds have bytes already.
func (r rootFS) fits(take, have int64) error {
	keep := r.total * rootMarginPercent / 100
	if r.avail-take >= keep {
		return nil
	}
	most := have + max(r.avail-keep, 0)
	return fmt.Errorf("the volume needs %s more of the root, which has %s free of %s: it keeps %d%% free, "+
		"so a volume of %s at most fits. Lower WS_SIGNOZ_STORAGE_CAP_GIB or WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT in "+
		"/etc/ws/values.yml", size(take), size(r.avail), size(r.total), rootMarginPercent, size(most))
}
