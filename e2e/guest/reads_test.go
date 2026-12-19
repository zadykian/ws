package guest

import (
	"regexp"
	"slices"
	"testing"
)

func TestPinnedSDKsListsEachSDKAsDotnetDoes(t *testing.T) {
	t.Parallel()
	toml := `# A comment.

[[sdk]]
version = "11.0.100"

[sdk.sha256]
version = "1.0.0"

[[sdk]]
version = "10.0.404"

[[sdk]]
version = "10.0.9"

[other]
version = "9.0.0"
`
	got := pinnedSDKs(toml)
	if want := []string{"10.0.9", "10.0.404", "11.0.100"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAtLeastComparesEachNumber(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		major, minor string
		want         bool
	}{
		{"2", "54", true},
		{"2", "60", true},
		{"3", "0", true},
		{"2", "6", false},
		{"2", "53", false},
		{"1", "99", false},
		{"", "54", false},
	} {
		if got := atLeast(c.major, c.minor, 2, 54); got != c.want {
			t.Errorf("atLeast(%q, %q, 2, 54): got %v, want %v", c.major, c.minor, got, c.want)
		}
	}
}

func TestGlobbedTakesASlashAsBashDoes(t *testing.T) {
	t.Parallel()
	prefix, suffix := "/i/node/", "/bin/node"
	for _, c := range []struct {
		text string
		want bool
	}{
		{"/i/node/24.1.0/bin/node", true},
		{"/i/node/a/b/bin/node", true},
		{"/i/node//bin/node", true},
		{"/i/node/bin/node", false},
		{"/usr/bin/node", false},
	} {
		if got := globbed(c.text, prefix, suffix); got != c.want {
			t.Errorf("globbed(%q): got %v, want %v", c.text, got, c.want)
		}
	}
}

func TestInstalledFromReadsTheInstalledVersionsSources(t *testing.T) {
	t.Parallel()
	head := "rex:\n  Installed: 1.2.3\n  Candidate: 2.0.0\n  Version table:\n"
	for _, c := range []struct {
		name, table string
		want        bool
	}{
		{"the installed version's source", "     2.0.0 500\n        500 http://archive.invalid/ubuntu r/universe amd64 Packages\n" +
			" *** 1.2.3 1001\n       1001 " + superlogical + " stable/main amd64 Packages\n        100 /var/lib/dpkg/status\n", true},
		{"another version's source", " *** 1.2.3 100\n        100 /var/lib/dpkg/status\n" +
			"     1.0.0 500\n        500 " + superlogical + " stable/main amd64 Packages\n", false},
		{"no installed version", "     1.2.3 500\n        500 " + superlogical + " stable/main amd64 Packages\n", false},
	} {
		if got := installedFrom(head+c.table, superlogical); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestExportedTakesTheValueOfEachLineThatMatches(t *testing.T) {
	t.Parallel()
	bashrc := "# ws's bashrc\nexport STARSHIP_CONFIG=/etc/ws/starship.toml\n" +
		"export ATUIN_CONFIG_DIR=/etc/ws/atuin ATUIN_DB_PATH=/var/lib/ws/history/history.db\nexport ATUIN_CONFIG_DIR=/a\n"
	for _, c := range []struct {
		re, want string
	}{
		{`^export STARSHIP_CONFIG=(.*)$`, "/etc/ws/starship.toml"},
		{`^export ATUIN_CONFIG_DIR=([^ ]*) `, "/etc/ws/atuin"},
		{`^export EDITOR=(.*)$`, ""},
	} {
		if got := exported(bashrc, regexp.MustCompile(c.re)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.re, got, c.want)
		}
	}
}

func TestCodenameReadsOsRelease(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ release, want string }{
		{"NAME=\"Ubuntu\"\nVERSION_CODENAME=resolute\nID=ubuntu\n", "resolute"},
		{"VERSION_CODENAME=\"resolute\"\n", "resolute"},
		{"NAME=Ubuntu\n", ""},
	} {
		if got := codename(c.release); got != c.want {
			t.Errorf("codename(%q): got %q, want %q", c.release, got, c.want)
		}
	}
}
