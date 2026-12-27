package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/check"
)

// TestServersAddWritesAnotherReleasesAddress wants WS_RELEASES_URL's address in the answers of both
// targets, and named on stderr. A plain HTTP address is named with its risk, and GitHub's is not
// named.
func TestServersAddWritesAnotherReleasesAddress(t *testing.T) {
	t.Parallel()
	const installs = "the new host installs install.sh and ws from "
	targets := map[string][]string{
		"metal": {"--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022"},
		"cloud": {"--target", "cloud", "--address", "vm.example", "--port", "22"},
	}
	for releases, note := range map[string]string{
		"http://10.0.2.2:8000": installs + "http://10.0.2.2:8000, as WS_RELEASES_URL is set, and over http:// " +
			"nothing checks that ws: boot the host on a network that you trust alone\n",
		"https://releases.example/ws": installs + "https://releases.example/ws, as WS_RELEASES_URL is set\n",
		check.DefaultReleases:         "",
	} {
		for target, flags := range targets {
			p, m := serverAddFixture(t)
			p.Releases = releases
			status, stdout, stderr := runWs(p, append([]string{"macos", "servers", "add", "lab"}, flags...)...)
			if status != 0 {
				t.Fatalf("%s from %s: status %d, stderr %q", target, releases, status, stderr)
			}
			data := stdout
			if target == "metal" {
				data = string(m.Files["/Volumes/CIDATA/user-data"])
			}
			if strings.Contains(data, "WS_RELEASES_URL="+releases+" WS_VERSION=") != (note != "") ||
				!strings.Contains(data, "    "+releases+"/download/v0.13.0/install.sh\n") {
				t.Errorf("%s from %s: the answers are\n%s", target, releases, data)
			}
			if strings.Contains(stderr, "WS_RELEASES_URL") != (note != "") || !strings.Contains(stderr, note) {
				t.Errorf("%s from %s: stderr %q, want the note %q", target, releases, stderr, note)
			}
		}
	}
}

// TestServersAddRefusesAReleasesAddressBeforeItWrites wants no answers, no file of the Mac's and no
// password asked where WS_RELEASES_URL is refused.
func TestServersAddRefusesAReleasesAddressBeforeItWrites(t *testing.T) {
	t.Parallel()
	for _, releases := range []string{"http://127.0.0.1:8000", "ftp://releases.example", "https://host/$(id)"} {
		p, m := serverAddFixture(t)
		p.Releases = releases
		status, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
		if status == 0 || !strings.Contains(stderr, "WS_RELEASES_URL is ") {
			t.Errorf("%s: status %d, stderr %q; want the address refused", releases, status, stderr)
		}
		_, answers := m.Files["/Volumes/CIDATA/user-data"]
		_, file := m.Files["/etc/ws/servers/lab/values.yml"]
		if answers || file || stdout != "" || len(p.Console.(*clitest.Console).Passwords) != 2 {
			t.Errorf("%s: answers %v, the Mac's file %v, stdout %q; want nothing written or asked", releases, answers, file, stdout)
		}
		if indexOf(m, macBootstrapCall) >= 0 {
			t.Errorf("%s: the bootstrap ran: %q", releases, m.Calls)
		}
	}
}
