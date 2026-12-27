package autoinstall

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/check"
)

// fetches returns the fetch of install.sh in the installer's user-data and in a cloud-config, and
// checks that the first boot's update takes no releases address.
func fetches(t *testing.T, r Release) []string {
	t.Helper()
	user, err := UserData(r, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	cloud, err := CloudConfig(r, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Autoinstall struct {
			LateCommands [][]string `yaml:"late-commands"`
			UserData     machine    `yaml:"user-data"`
		} `yaml:"autoinstall"`
	}
	var vm machine
	parseYAML(t, user, &doc)
	parseYAML(t, cloud, &vm)
	for _, m := range []machine{doc.Autoinstall.UserData, vm} {
		checkMachine(t, m, hostValues)
	}
	return []string{doc.Autoinstall.LateCommands[1][6], vm.Runcmd[1][2]}
}

func TestAnswersFetchFromTheReleasesAddress(t *testing.T) {
	t.Parallel()
	for _, script := range fetches(t, github) {
		if !strings.Contains(script, "curl -fsSL --proto =https --tlsv1.2 ") ||
			!strings.Contains(script, "    https://github.com/zadykian/ws/releases/download/"+tag+"/install.sh\n") ||
			strings.Contains(script, "WS_RELEASES_URL") {
			t.Errorf("GitHub's fetch is\n%s", script)
		}
	}
	// given is WS_RELEASES_URL, and each fetch names it with no slash at its end. Plain HTTP is
	// allowed for an http:// address alone.
	for given, proto := range map[string]string{
		"http://10.0.2.2:8000":                 "=http,https",
		"http://10.0.2.2:8000/":                "=http,https",
		"https://example.test/a_b-c/releases/": "=https",
	} {
		address := strings.TrimRight(given, "/")
		for _, script := range fetches(t, Release{Tag: tag, InstallSum: stubSum, Releases: given}) {
			if !strings.Contains(script, "curl -fsSL --proto "+proto+" --tlsv1.2 ") ||
				!strings.Contains(script, "    "+address+"/download/"+tag+"/install.sh\n") ||
				!strings.Contains(script, "\nWS_RELEASES_URL="+address+" WS_VERSION="+tag+` sh "$dir/install.sh"`) ||
				strings.Contains(script, "github.com") {
				t.Errorf("the fetch from %s is\n%s", given, script)
			}
		}
	}
}

// TestReleaseOfHoldsGitHubsAddressAsNone wants both callers to pass WS_RELEASES_URL's default as
// it stands.
func TestReleaseOfHoldsGitHubsAddressAsNone(t *testing.T) {
	t.Parallel()
	for _, given := range []string{"", check.DefaultReleases, check.DefaultReleases + "/"} {
		r, err := ReleaseOf(tag, stubSum, given)
		if err != nil || r != github || r.Address() != check.DefaultReleases || r.PlainHTTP() {
			t.Errorf("ReleaseOf(%q) = %+v, %v; want GitHub's", given, r, err)
		}
	}
}

func TestAnswersRefuseAnUnsafeAddress(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"10.0.2.2:8000", "ftp://host/r", "file:///r", "http://", "http:///r", "http://:80/r", "http://host:x/r",
		"https://user@host/r", "https://host/r?a", "https://host/r#a", "https://host/a b", "https://host/$(id)",
		"https://host/r;id", "https://host/r'", "https://host/r\nid", "https://host/%41", "https://host/~r",
		// The new host would read each as itself.
		"http://127.0.0.1:8000", "https://127.1.2.3/r", "http://localhost/r", "https://LocalHost:8443",
		"http://lab.localhost:80/r", "http://0.0.0.0:8000", "http://127.1/r", "http://2130706433/r", "http://0x7f.1:8000",
		"http://0177.0.0.1/r", "http://192.168.1.010/r", "https://lab.7./r",
	} {
		if _, err := ReleaseOf(tag, stubSum, address); err == nil || !strings.Contains(err.Error(), "WS_RELEASES_URL") {
			t.Errorf("ReleaseOf took the address %q: %v", address, err)
		}
		r := Release{Tag: tag, InstallSum: stubSum, Releases: address}
		if _, err := UserData(r, answersOf(hostValues)); err == nil {
			t.Errorf("UserData took the address %q", address)
		}
	}
}
