package values

import (
	"strings"
	"testing"
)

func TestBaseRefusesANegativeSwapSize(t *testing.T) {
	t.Parallel()
	for in, ok := range map[string]bool{"": true, "WS_BASE_SWAP_SIZE_MIB: 0\n": true, "WS_BASE_SWAP_SIZE_MIB: 64\n": true,
		"WS_BASE_SWAP_SIZE_MIB: -1\n": false} {
		_, err := Parse([]byte(in))
		if ok != (err == nil) || !ok && !strings.Contains(err.Error(), "WS_BASE_SWAP_SIZE_MIB is -1") {
			t.Errorf("Parse(%q) = %v, want taken %v", in, err, ok)
		}
	}
}

func TestBaseRefusesASwappinessOutOfRange(t *testing.T) {
	t.Parallel()
	for value, ok := range map[string]bool{"0": true, "200": true, "-1": false, "201": false} {
		_, err := Parse([]byte("WS_BASE_SWAPPINESS: " + value + "\n"))
		if ok != (err == nil) || !ok && !strings.Contains(err.Error(), "WS_BASE_SWAPPINESS is "+value+": it takes") {
			t.Errorf("WS_BASE_SWAPPINESS %s: Parse = %v, want taken %v", value, err, ok)
		}
	}
}

// Every guest's copy takes the host's switch, and its own file may not name one: a copy with the
// key twice would not read in the guest.
func TestEachGuestTakesTheHostsNightlyUpgrades(t *testing.T) {
	t.Parallel()
	own := map[string]string{"build": plainBuild}
	for value, want := range map[string]bool{"": true, "WS_NIGHTLY_UPGRADES_ENABLED: false\n": false} {
		for _, g := range loadedHost(t, labAndBuild+value, own).Incus.Guests {
			if v, err := Parse(Pushed([]byte(own[g.Name]), g.PushedKeys())); err != nil || v.Base.NightlyUpgrades != want {
				t.Errorf("host %q: %s's copy gives %t, %v; want %t", value, g.Name, v.Base.NightlyUpgrades, err, want)
			}
		}
	}
	const (
		file = "/etc/ws/guests/lab/values.yml holds "
		mend = ", which the host writes: take each out, and set it in the host's file"
	)
	// A value that no machine takes is refused as the host's key too, and both keys are named at once.
	for own, held := range map[string]string{
		"WS_NIGHTLY_UPGRADES_ENABLED: false\n": "WS_NIGHTLY_UPGRADES_ENABLED", "WS_NIGHTLY_UPGRADES_ENABLED: 25\n": "WS_NIGHTLY_UPGRADES_ENABLED",
		"WS_NIGHTLY_UPGRADES_ENABLED: false\n" + oneKey: "WS_KEYS and WS_NIGHTLY_UPGRADES_ENABLED",
	} {
		if err := loadErr(labAndBuild, map[string]string{"lab": own}); err == nil || err.Error() != file+held+mend {
			t.Errorf("%q in lab's file: LoadHost = %v, want %q", own, err, file+held+mend)
		}
	}
}

// A guest's values set refuses the host's keys, which the host's next setup would write over.
func TestSetGuestRefusesTheHostsKeys(t *testing.T) {
	t.Parallel()
	for _, key := range hostKeys {
		const want = " is the host's: set it in the host's file, as the host writes it into this one"
		if _, err := SetGuest([]byte("---\n"), key, "5"); err == nil || err.Error() != key+want {
			t.Errorf("%s: SetGuest = %v, want %q", key, err, key+want)
		}
	}
	if got, err := SetGuest([]byte("---\n"), "WS_BASE_SWAPPINESS", "20"); err != nil || string(got) != "---\nWS_BASE_SWAPPINESS: 20\n" {
		t.Errorf("a key of the guest's own: SetGuest = %q, %v", got, err)
	}
}
