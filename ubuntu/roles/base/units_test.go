package base_test

import (
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// miseFiles are the mise files that every side of the role holds.
var miseFiles = []string{"mise.guest.toml", "mise.host.toml"}

// gitCorePrint is Launchpad's fingerprint of the git-core PPA's signing key.
const gitCorePrint = "F911AB184317630C59970973E363C90F8F1B6217"

// A git below 2.54 lacks the hooks that git's config holds, so git comes from the PPA, whose key
// the source pins by the fingerprint that Launchpad lists.
func TestGitComesFromThePPAByItsPinnedKey(t *testing.T) {
	t.Parallel()
	for _, file := range miseFiles {
		t.Run(file, func(t *testing.T) { testGitComesFromThePPAByItsPinnedKey(t, file) })
	}
}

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
	t.Parallel()
	for _, file := range miseFiles {
		t.Run(file, func(t *testing.T) { testUpgradesAllowThePPAsOrigin(t, file) })
	}
}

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

// apt's services work whenever the night starts one: an interval of a day skips a night whose run
// starts less than a day after the last upgrade. The hook moves the stamp that upgrades.go reads.
func TestAptWorksWheneverItStarts(t *testing.T) {
	t.Parallel()
	conf, err := os.ReadFile("files/20auto-upgrades")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`APT::Periodic::Update-Package-Lists "always";`, `APT::Periodic::Unattended-Upgrade "always";`,
		`APT::Update::Post-Invoke-Success:: "touch /var/lib/apt/periodic/update-success-stamp || true";`,
	} {
		if !strings.Contains(string(conf), "\n"+want+"\n") {
			t.Errorf("files/20auto-upgrades lacks %s", want)
		}
	}
}

// unattended-upgrades schedules no reboot of its own, which no work could recall. apt reads its files
// in order, so the reboot's file sorts after the stock 50unattended-upgrades.
func TestUnattendedUpgradesRebootsNoHost(t *testing.T) {
	t.Parallel()
	const name = "51unattended-upgrades-reboot"
	conf, err := os.ReadFile("files/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if want := `Unattended-Upgrade::Automatic-Reboot "false";`; !strings.Contains(string(conf), want+"\n") {
		t.Errorf("files/%s lacks %s", name, want)
	}
	spec, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spec), `path = "/etc/apt/apt.conf.d/`+name+`"`) {
		t.Errorf("units.toml.tmpl writes no /etc/apt/apt.conf.d/%s", name)
	}
}

// needrestart reads each .conf of its conf.d, and restarts no unit that a pattern there matches. On each
// side ws writes one that matches the night's run, whose file the spec writes.
func TestNeedrestartDefersTheNightsUnit(t *testing.T) {
	t.Parallel()
	spec, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	units := regexp.MustCompile(`(?m)^path = "/etc/systemd/system/(.+\.service)"$`).FindAllSubmatch(spec, -1)
	if len(units) != 1 {
		t.Fatalf("units.toml.tmpl writes %d services, want the night's alone", len(units))
	}
	deferred := regexp.MustCompile(`(?m)^\$nrconf\{override_rc\}\{qr\((.+)\)\} = 0;$`)
	for _, side := range []string{"host", "guest"} {
		m, us := sideUnits(t, side)
		u := rolestest.Unit(t, us, "file/base-needrestart")
		if err := u.Step.Apply(t.Context(), rolestest.Plan(t, u)); err != nil {
			t.Fatal(err)
		}
		var pattern [][]byte
		for file, conf := range m.Files {
			if ok, err := path.Match("/etc/needrestart/conf.d/*.conf", file); err != nil {
				t.Fatal(err)
			} else if ok {
				pattern = deferred.FindSubmatch(conf)
			}
		}
		if pattern == nil {
			t.Errorf("a %s's /etc/needrestart/conf.d defers no unit", side)
			continue
		}
		if ok, err := regexp.Match(string(pattern[1]), units[0][1]); err != nil || !ok {
			t.Errorf("a %s's pattern %s matches %s: %v, %v; want a match", side, pattern[1], units[0][1], ok, err)
		}
	}
}

// sideUnits loads the role's spec, with its files, on a fake machine of side, host or guest, with
// the values of an empty file.
func sideUnits(t *testing.T, side string) (*effecttest.Machine, []kind.Unit) {
	specs := rolestest.Specs(t, "base/units.toml.tmpl", "base/files/20auto-upgrades",
		"base/files/51unattended-upgrades-reboot", "base/files/journald-syslog.conf",
		"base/files/needrestart-ws-upgrade.conf",
		"base/files/99-swappiness.conf.tmpl", "base/files/99-cores.conf", "base/files/99-core-limit.conf",
		"base/files/99-tcp.conf", "base/files/ws-upgrade.guest.service", "base/files/ws-upgrade.host.service",
		"base/files/ws-upgrade.timer")
	var data any
	var err error
	if side == "host" {
		data, err = values.ParseHost(nil)
	} else {
		data, err = values.Parse(nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: data, Side: side, Self: rolestest.Self}
	us, err := kind.Load(e, specs)
	if err != nil {
		t.Fatal(err)
	}
	return m, us
}

// Ubuntu names fd's program fdfind, so the host and each guest link fd's name to it, as the Mac's
// formula names it.
func TestFdLinksToFdfindOnEachSide(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"host", "guest"} {
		m, us := sideUnits(t, side)
		for _, d := range []string{"/usr", "/usr/local", "/usr/local/bin"} {
			m.Dirs[d] = 0o755
		}
		u := rolestest.Unit(t, us, "file/base-fd")
		p := rolestest.Plan(t, u)
		if got := rolestest.Changes(t, u); !slices.Equal(got, []string{"link /usr/local/bin/fd to /usr/bin/fdfind"}) {
			t.Fatalf("a %s's first plan = %q, want the link", side, got)
		}
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		if got := m.Links["/usr/local/bin/fd"]; got != "/usr/bin/fdfind" {
			t.Errorf("a %s's /usr/local/bin/fd links to %q, want /usr/bin/fdfind", side, got)
		}
		if got := rolestest.Changes(t, u); len(got) != 0 {
			t.Errorf("a %s's second plan = %q, want none", side, got)
		}
	}
}
