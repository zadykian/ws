package values

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestParseHostEmptyGivesDefault(t *testing.T) {
	t.Parallel()
	got, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultHost()
	if !hostAlike(t, got, want) {
		t.Errorf("ParseHost(nil) = %+v, want %+v", got, want)
	}
}

// hostAlike says whether a and b give yaml the same text.
func hostAlike(t *testing.T, a, b Host) bool {
	textA, errA := yaml.Marshal(a)
	textB, errB := yaml.Marshal(b)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	return string(textA) == string(textB)
}

// A host's file holds the keys of its own roles, and no guest's: a key that no role of the host
// reads is a typo there.
func TestParseHostRefusesAGuestsKey(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WS_ZED_NOFILE", "WS_NVIDIA_GPU", "WS_SELF_CONTAINED"} {
		if _, err := ParseHost([]byte(key + ": x\n")); err == nil || !strings.Contains(err.Error(), "field "+key) {
			t.Errorf("ParseHost with %s = %v, want it refused as no key of the host's", key, err)
		}
	}
}

func TestParseHostChecksTheSectionsItHolds(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"WS_BASE_SWAPPINESS: 400\n":               "WS_BASE_SWAPPINESS is 400",
		"WS_DOCKER_BUILD_CACHE_KEEP_DAYS: -1\n":   "WS_DOCKER_BUILD_CACHE_KEEP_DAYS is -1",
		"WS_CABLE_INTERFACE: a/b\n":               "WS_CABLE_INTERFACE",
		"WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE: x": "WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE",
	} {
		if _, err := ParseHost([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseHost(%q) = %v, want it to say %q", in, err, want)
		}
	}
}

// madeUpPrint is a fingerprint of no real key, of the form that ssh-keygen -l prints.
const madeUpPrint = "SHA256:fiFJzFdXdvmJqqdl3S+P5K5/DWDLMZy5Ef6q1NqQyDw"

// WS_SECURITY_MAC_KEY_FINGERPRINT is the Mac key's fingerprint, as ssh-keygen -l prints it. Empty,
// it passes here, and the host's lockout guard refuses it.
func TestParseHostTakesTheMacKeysFingerprint(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_SECURITY_MAC_KEY_FINGERPRINT: " + madeUpPrint + "\n"))
	if err != nil || h.Security.MacKeyFingerprint != madeUpPrint {
		t.Errorf("ParseHost = %q, %v, want %s", h.Security.MacKeyFingerprint, err, madeUpPrint)
	}
	if h, err := ParseHost(nil); err != nil || h.Security.MacKeyFingerprint != "" {
		t.Errorf("ParseHost(nil) = %q, %v, want it empty", h.Security.MacKeyFingerprint, err)
	}
	for _, value := range []string{
		"MD5:16:27:ac:a5:76:28:2d:36:63:1b:56:4d:eb:df:a6:48", madeUpPrint[:len(madeUpPrint)-1], madeUpPrint + "=",
		"ssh-ed25519 AAAA", strings.ToLower(madeUpPrint),
	} {
		if _, err := ParseHost([]byte("WS_SECURITY_MAC_KEY_FINGERPRINT: '" + value + "'\n")); err == nil || !strings.Contains(err.Error(), "WS_SECURITY_MAC_KEY_FINGERPRINT") {
			t.Errorf("ParseHost of %q = %v, want it refused", value, err)
		}
	}
	if _, err := Parse([]byte("WS_SECURITY_MAC_KEY_FINGERPRINT: " + madeUpPrint + "\n")); err == nil {
		t.Error("a guest's file takes WS_SECURITY_MAC_KEY_FINGERPRINT, want it refused as the host's own")
	}
}
