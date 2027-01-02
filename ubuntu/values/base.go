package values

import "fmt"

const (
	// maxSwappiness is the kernel's highest vm.swappiness.
	maxSwappiness = 200
	// nightlyUpgradesKey is the key of Base.NightlyUpgrades.
	nightlyUpgradesKey = "WS_NIGHTLY_UPGRADES_ENABLED"
)

// check refuses a swappiness that the kernel cannot take. base's units take it unchanged, so a wrong
// one fails the load.
func (b Base) check() error {
	if b.Swappiness < 0 || b.Swappiness > maxSwappiness {
		return fmt.Errorf("WS_SWAPPINESS is %d: it takes a whole number from 0 to %d", b.Swappiness, maxSwappiness)
	}
	return nil
}

// nightlyUpgrades is the host's switch as each guest's copy takes it, the default too. So one
// key turns the night's upgrades off on a host and its guests.
func (h Host) nightlyUpgrades() string {
	return fmt.Sprintf("%s: %t\n", nightlyUpgradesKey, h.Base.NightlyUpgrades)
}
