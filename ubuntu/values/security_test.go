package values

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/loginkeys"
)

// oneKey is a host's WS_KEYS of a key that ws's own list lacks. pushedKey is the lines that each
// guest's copy takes of it, with the host's switch of the upgrades, here the default.
const (
	oneKey    = "WS_KEYS: [{name: spare, key: " + spareLine + "}]\n"
	pushedKey = "WS_KEYS:\n    - name: spare\n      key: " + spareLine + "\nWS_NIGHTLY_UPGRADES_ENABLED: true\n"
	spareLine = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f spare"
)

// A file that names no list, or null, follows the release's.
func TestUnsetKeysFollowTheRelease(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][]string{
		"":                loginkeys.Default().Lines(),
		"WS_KEYS:\n":      loginkeys.Default().Lines(),
		"WS_KEYS: null\n": loginkeys.Default().Lines(),
		oneKey:            {spareLine},
	} {
		v, err := Parse([]byte(in))
		if err != nil || !slices.Equal(v.Security.KeyLines(), want) {
			t.Errorf("a guest's %q gives %q, %v; want %q", in, v.Security.KeyLines(), err, want)
		}
		h, err := ParseHost([]byte(in))
		if err != nil || !slices.Equal(h.Security.KeyLines(), want) {
			t.Errorf("a host's %q gives %q, %v; want %q", in, h.Security.KeyLines(), err, want)
		}
	}
	if _, err := ParseHost([]byte("WS_KEYS: []\n")); err == nil || !strings.Contains(err.Error(), "WS_KEYS is an empty list") {
		t.Errorf("an empty list = %v, want it refused", err)
	}
}

// Every guest takes the host's list, ws's own whole where the host sets none.
func TestEachGuestTakesTheHostsKeys(t *testing.T) {
	t.Parallel()
	for host, want := range map[string][]string{
		labAndBuild:                     loginkeys.Default().Lines(),
		labAndBuild + "WS_KEYS: null\n": loginkeys.Default().Lines(),
		labAndBuild + oneKey:            {spareLine},
	} {
		own := map[string]string{"build": plainBuild}
		for _, g := range loadedHost(t, host, own).Incus.Guests {
			v, err := Parse(Pushed([]byte(own[g.Name]), g.PushedKeys()))
			if err != nil || v.Security.Keys == nil || !slices.Equal(v.Security.KeyLines(), want) {
				t.Errorf("%s's copy gives %+v, %v; want %q", g.Name, v.Security.Keys, err, want)
			}
		}
	}
}

// A guest's own file may not name the list, whatever its value: a copy with the key twice would
// not read in the guest.
func TestAGuestsFileRefusesTheKeys(t *testing.T) {
	t.Parallel()
	const want = "/etc/ws/guests/lab/values.yml holds WS_KEYS, which the host writes: take each out, and set it in the host's file: edit /etc/ws/guests/lab/values.yml by hand"
	for _, key := range []string{oneKey, "WS_KEYS:\n", "WS_KEYS: null\n", "<<: {" + strings.TrimSpace(oneKey) + "}\n"} {
		if err := loadErr(labAndBuild, map[string]string{"lab": gpuLab + key}); err == nil || err.Error() != want {
			t.Errorf("%q in lab's file: LoadHost = %v, want %q", key, err, want)
		}
	}
}
