package values

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// unsetByDefault is each key whose default is empty, and why. The machine sizes it, or empty turns
// its part off, or only the machine knows it, and its page tells where to read it.
var unsetByDefault = map[string]string{
	"WS_SWAP_SIZE_MIB":                     "the RAM, rounded up to a whole GiB",
	"WS_CLAUDE_MARKETPLACES":               "none but the toolkit's",
	"WS_DOCKER_MEMORY_MAX":                 "a share of the machine's memory",
	"WS_DOCKER_CPU_QUOTA":                  "a share of the machine's CPUs",
	"WS_DOCKER_BUILD_CACHE_RESERVED_SPACE": "a share of the disk",
	"WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE": "a share of the disk",
	"WS_DOCKER_BUILD_CACHE_MIN_FREE_SPACE": "a share of the disk",
	"WS_VPN_ENABLED":                       "off: the one host that runs the fleet's VPN turns it on",
	"WS_VPN_DNS":                           "the VPN's resolver, which the host pushes from the secrets",
	"WS_VPN_DOMAINS":                       "the VPN's domains, which the host pushes from the secrets",
	"WS_GIT_CLONES":                        "no clone",
	"WS_NVIDIA_GPU_ENABLED":                "no card in the guest",
	"WS_REVIEW":                            "no reviewer, but in the guest named review",
	"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT":   "an eighth of root's drive, or a quarter of root",
	"WS_SLOT":                              "slot 0",
	"WS_INCUS_POOL_SOURCE":                 "ws-pool beside root: a cloud VM names its volume",
	"WS_KEYS":                              "ws's own list, which each release may change",
	"WS_FORKS_SEMAPHORES":                  "no semaphore",
}

// TestEveryKeyTakesADefaultOrSaysWhyNone holds a new key of either side's file to a default, or to
// a line of unsetByDefault.
func TestEveryKeyTakesADefaultOrSaysWhyNone(t *testing.T) {
	t.Parallel()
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

// field is a key of the file, a table too.
type field struct {
	name string
	// place leads to the field in the values type.
	place []int
}

// fields lists the keys of a struct at place, and of the structs inlined in it.
func fields(t reflect.Type, place []int) []field {
	var all []field
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		at := append(slices.Clone(place), i)
		name, options, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if name == "-" {
			continue
		}
		if options == "inline" {
			all = append(all, fields(f.Type, at)...)
		} else {
			all = append(all, field{name, at})
		}
	}
	return all
}
