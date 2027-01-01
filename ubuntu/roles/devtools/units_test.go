package devtools_test

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// source is what the tests read of an apt source in mise.guest.toml.
type source struct {
	URIs        string `toml:"uris"`
	Suites      string `toml:"suites"`
	Components  string `toml:"components"`
	Key         string `toml:"key"`
	PPA         string `toml:"ppa"`
	Fingerprint any    `toml:"fingerprint"`
}

// fingerprints returns the source's fingerprints, a string or a list.
func (s source) fingerprints() []string {
	switch f := s.Fingerprint.(type) {
	case string:
		return []string{f}
	case []any:
		var out []string
		for _, v := range f {
			out = append(out, v.(string)) //nolint:forcetypeassert // a test of TOML read as strings
		}
		return out
	}
	return nil
}

type miseConfig struct {
	Bootstrap struct {
		Apt struct {
			Sources map[string]source `toml:"sources"`
		} `toml:"apt"`
		Packages map[string]string `toml:"packages"`
	} `toml:"bootstrap"`
	// Tools holds a version, or a table with one.
	Tools map[string]any `toml:"tools"`
}

// readConfig reads the guest's own mise file.
func readConfig(t *testing.T) miseConfig {
	return readMise(t, "mise.guest.toml")
}

// readMise reads the role's mise file of the name.
func readMise(t *testing.T, name string) miseConfig {
	text, err := os.ReadFile(name) //nolint:gosec // a mise file of the role, named by the test
	if err != nil {
		t.Fatal(err)
	}
	var c miseConfig
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// Each source pins its key by one or more fingerprints, each in the form that mise's apt reads.
func TestDevtoolsSourcesPinTheirKeys(t *testing.T) {
	t.Parallel()
	want := map[string]source{
		"charm": {URIs: "https://repo.charm.sh/apt/", Suites: "*", Components: "*",
			Key: "https://repo.charm.sh/apt/gpg.key"},
		"github-cli": {URIs: "https://cli.github.com/packages", Suites: "stable", Components: "main",
			Key: "https://cli.github.com/packages/githubcli-archive-keyring.asc"},
	}
	got := readConfig(t).Bootstrap.Apt.Sources
	if len(got) != len(want) {
		t.Errorf("%d sources, want %d", len(got), len(want))
	}
	hex := regexp.MustCompile(`^[0-9A-F]{40}$`)
	for name, w := range want {
		g := got[name]
		fp := g.fingerprints()
		g.Fingerprint = nil
		if g != w {
			t.Errorf("%s: %+v, want %+v", name, g, w)
		}
		if len(fp) == 0 {
			t.Errorf("%s pins no fingerprint of its key", name)
		}
		for _, f := range fp {
			if !hex.MatchString(f) {
				t.Errorf("%s: the fingerprint %q is not 40 hex digits", name, f)
			}
		}
	}
}

// The unattended-upgrades pattern names the origin, the suite and the host of gh's source.
func TestGHUpgradesAllowTheRepository(t *testing.T) {
	t.Parallel()
	gh := readConfig(t).Bootstrap.Apt.Sources["github-cli"]
	u, err := url.Parse(gh.URIs)
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("files/52unattended-upgrades-github-cli")
	if err != nil {
		t.Fatal(err)
	}
	want := `"origin=gh,codename=` + gh.Suites + `,site=` + u.Host + `";`
	if !strings.Contains(string(text), want) {
		t.Errorf("52unattended-upgrades-github-cli lacks %s", want)
	}
}
