package values

import (
	"reflect"
	"testing"
)

// unsetByDefault is each key whose default is empty, and why. The machine sizes it, or empty turns
// its part off, or only the machine knows it, and its page tells where to read it.
var unsetByDefault = map[string]string{
	"WS_BASE_SWAP_SIZE_MIB":                "the RAM, rounded up to a whole GiB",
	"WS_CLAUDE_MARKETPLACES":               "none but the toolkit's",
	"WS_DOCKER_MEMORY_MAX":                 "a share of the machine's memory",
	"WS_DOCKER_CPU_QUOTA":                  "a share of the machine's CPUs",
	"WS_DOCKER_BUILD_CACHE_RESERVED_SPACE": "a share of the disk",
	"WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE": "a share of the disk",
	"WS_DOCKER_BUILD_CACHE_MIN_FREE_SPACE": "a share of the disk",
	"WS_IKEWARD_VIA_HOST":                  "no guest reaches the VPN",
	"WS_IKEWARD_DNS":                       "the VPN's resolver, which only its profile knows",
	"WS_IKEWARD_DOMAINS":                   "the VPN's domains, which only its profile knows",
	"WS_IKEWARD_PROFILE":                   "no VPN",
	"WS_IKEWARD_FLOORS":                    "the VPN's ranges, which only its profile knows",
	"WS_GIT_CLONES":                        "no clone",
	"WS_NVIDIA_GPU":                        "no card in the guest",
	"WS_REVIEW":                            "no reviewer, but in the guest named review",
	"WS_CABLE_INTERFACE":                   "no cable: the port is the host's own",
	"WS_SECURITY_MAC_KEY_FINGERPRINT":      "the Mac key's, which servers add writes",
	"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT":   "an eighth of root's drive, or a quarter of root",
	"WS_SLOT":                              "slot 0",
	"WS_INCUS_POOL_SOURCE":                 "ws-pool beside root: a cloud VM names its volume",
	"WS_FORKS_SEMAPHORES":                  "no semaphore",
}

// TestEveryKeyTakesADefaultOrSaysWhyNone holds a new key of either side's file to a default, or to
// a line of unsetByDefault.
func TestEveryKeyTakesADefaultOrSaysWhyNone(t *testing.T) {
	seen := map[string]bool{}
	for _, side := range []any{Default(), DefaultHost()} {
		v := reflect.ValueOf(side)
		for _, f := range fields(v.Type(), nil) {
			seen[f.name] = true
			_, unset := unsetByDefault[f.name]
			switch empty := isEmpty(v.FieldByIndex(f.place)); {
			case empty && !unset:
				t.Errorf("%s has no default: give it one, or say in unsetByDefault why none", f.name)
			case !empty && unset:
				t.Errorf("%s has a default, but unsetByDefault lists it", f.name)
			}
		}
	}
	for name := range unsetByDefault {
		if !seen[name] {
			t.Errorf("unsetByDefault lists %s, which is no key", name)
		}
	}
}

// isEmpty reports whether a key's value is unset: its zero, or a list or a map with nothing in it.
func isEmpty(v reflect.Value) bool {
	if k := v.Kind(); k == reflect.Map || k == reflect.Slice {
		return v.Len() == 0
	}
	return v.IsZero()
}
