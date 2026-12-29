package values

import "fmt"

const (
	// maxSwappiness is the kernel's highest vm.swappiness.
	maxSwappiness = 200
	// nightlyUpgradesKey is the key of Base.NightlyUpgrades.
	nightlyUpgradesKey = "WS_NIGHTLY_UPGRADES_ENABLED"
)

// check refuses a swap size or a swappiness that the kernel cannot take. base's units take each
// unchanged, so a wrong one fails the load, before any unit changes the swap.
func (b Base) check() error {
	if b.SwapSizeMiB != nil && *b.SwapSizeMiB < 0 {
		return fmt.Errorf("WS_BASE_SWAP_SIZE_MIB is %d: it takes a whole number of MiB, or 0 for none", *b.SwapSizeMiB)
	}
	if b.Swappiness < 0 || b.Swappiness > maxSwappiness {
		return fmt.Errorf("WS_BASE_SWAPPINESS is %d: it takes a whole number from 0 to %d", b.Swappiness, maxSwappiness)
	}
	return nil
}

// nightlyUpgrades is the host's switch as each guest's copy takes it, the default too. So one
// key turns the night's upgrades off on a host and its guests.
func (h Host) nightlyUpgrades() string {
	return fmt.Sprintf("%s: %t\n", nightlyUpgradesKey, h.Base.NightlyUpgrades)
}
