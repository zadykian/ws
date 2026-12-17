package host

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// The real machine's check 34. The vdev under Incus's pool takes ashift 12 or more. A disk of 4 KiB
// sectors writes twice for each block of a lower one.

// ashift holds where the label of the pool's device names an ashift of 12 or more.
func ashift(ctx context.Context) error {
	device, err := text(ctx, "incus", "storage", "get", "ws", "volatile.initial_source")
	if err != nil {
		return err
	}
	label, err := text(ctx, "zdb", "-l", device)
	if err != nil {
		return err
	}
	for line := range strings.Lines(label) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "ashift:" {
			continue
		}
		shift, err := strconv.Atoi(fields[1])
		if err != nil {
			return fmt.Errorf("the label of %s names the ashift %q", device, fields[1])
		}
		if shift < 12 {
			return fmt.Errorf("the vdev's ashift is %d, want 12 or more", shift)
		}
		return nil
	}
	return fmt.Errorf("the label of %s names no ashift", device)
}
