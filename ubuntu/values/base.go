package values

import "fmt"

// nightlyUpgradesKey is the key of Base.NightlyUpgrades.
const nightlyUpgradesKey = "WS_NIGHTLY_UPGRADES_ENABLED"

// nightlyUpgrades is the host's switch as each guest's copy takes it, the default too. So one
// key turns the night's upgrades off on a host and its guests.
func (h Host) nightlyUpgrades() string {
	return fmt.Sprintf("%s: %t\n", nightlyUpgradesKey, h.Base.NightlyUpgrades)
}
