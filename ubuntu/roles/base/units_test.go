package base_test

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// miseFiles are the mise files that every side of the role holds.
var miseFiles = []string{"mise.guest.toml", "mise.host.toml"}

// gitCorePrint is Launchpad's fingerprint of the git-core PPA's signing key.
const gitCorePrint = "F911AB184317630C59970973E363C90F8F1B6217"

// A git below 2.54 lacks the hooks that git's config holds, so git comes from the PPA, whose key
// the source pins by the fingerprint that Launchpad lists.
func TestGitComesFromThePPAByItsPinnedKey(t *testing.T) {
	for _, file := range miseFiles {
		t.Run(file, func(t *testing.T) { testGitComesFromThePPAByItsPinnedKey(t, file) })
	}
}

// testGitComesFromThePPAByItsPinnedKey is TestGitComesFromThePPAByItsPinnedKey for the mise file named file.
func testGitComesFromThePPAByItsPinnedKey(t *testing.T, file string) {
	text, err := os.ReadFile(file) //nolint:gosec // a mise file of the role, named by the test
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Apt struct {
				Sources map[string]struct {
					PPA         string `toml:"ppa"`
					Fingerprint string `toml:"fingerprint"`
				} `toml:"sources"`
			} `toml:"apt"`
			Packages map[string]string `toml:"packages"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	src, ok := c.Bootstrap.Apt.Sources["git-core"]
	if !ok {
		t.Fatal("no source git-core")
	}
	if src.PPA != "git-core/ppa" {
		t.Errorf("ppa %q, want git-core/ppa", src.PPA)
	}
	if got := strings.ReplaceAll(src.Fingerprint, " ", ""); got != gitCorePrint {
		t.Errorf("fingerprint %q, want %s", src.Fingerprint, gitCorePrint)
	}
	if c.Bootstrap.Packages["apt:git"] != "latest" {
		t.Errorf("apt:git is %q, want latest", c.Bootstrap.Packages["apt:git"])
	}
}

// Unattended upgrades take a package from an origin that their config allows. The PPA's git is
// above Ubuntu's, so without the PPA's origin git would stay at its first install.
func TestUpgradesAllowThePPAsOrigin(t *testing.T) {
	for _, file := range miseFiles {
		t.Run(file, func(t *testing.T) { testUpgradesAllowThePPAsOrigin(t, file) })
	}
}

// testUpgradesAllowThePPAsOrigin is TestUpgradesAllowThePPAsOrigin for the mise file named file.
func testUpgradesAllowThePPAsOrigin(t *testing.T, file string) {
	text, err := os.ReadFile(file) //nolint:gosec // a mise file of the role, named by the test
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Files map[string]struct {
				Source string `toml:"source"`
			} `toml:"files"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	const dest = "/etc/apt/apt.conf.d/52unattended-upgrades-git-core"
	f, ok := c.Bootstrap.Files[dest]
	if !ok {
		t.Fatalf("no file %s", dest)
	}
	conf, err := os.ReadFile(f.Source)
	if err != nil {
		t.Fatal(err)
	}
	want := `"origin=LP-PPA-git-core,codename=${distro_codename}";`
	if !strings.Contains(string(conf), want) {
		t.Errorf("%s lacks %s", f.Source, want)
	}
}

// A host reboots for a kernel's fix at 04:00 on its own, as no one may be there to reboot it. apt
// reads its files in order, so the reboot's file sorts after the stock 50unattended-upgrades.
func TestAHostRebootsAfterAnUpgradeAtFour(t *testing.T) {
	const name = "51unattended-upgrades-reboot"
	conf, err := os.ReadFile("files/" + name)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Unattended-Upgrade::Automatic-Reboot "true";`, `Unattended-Upgrade::Automatic-Reboot-Time "04:00";`} {
		if !strings.Contains(string(conf), want+"\n") {
			t.Errorf("files/%s lacks %s", name, want)
		}
	}
	spec, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spec), `path = "/etc/apt/apt.conf.d/`+name+`"`) {
		t.Errorf("units.toml.tmpl writes no /etc/apt/apt.conf.d/%s", name)
	}
}
