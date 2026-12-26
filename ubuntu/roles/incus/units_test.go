package incus

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// Zabbly's LTS and stable repositories share their Origin, so the pattern names the label of the one
// that the source holds, or an upgrade could leave the LTS.
func TestUpgradesAllowTheLTSRepository(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Apt struct {
				Sources map[string]struct {
					URIs string `toml:"uris"`
				} `toml:"sources"`
			} `toml:"apt"`
			Files map[string]struct {
				Source string `toml:"source"`
			} `toml:"files"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	host, lts, _ := strings.Cut(strings.TrimPrefix(c.Bootstrap.Apt.Sources["incus"].URIs, "https://"), "/incus/")
	conf, err := os.ReadFile(c.Bootstrap.Files["/etc/apt/apt.conf.d/52unattended-upgrades-incus"].Source)
	if err != nil {
		t.Fatal(err)
	}
	want := "Unattended-Upgrade::Origins-Pattern {\n\t\"origin=" + host + ",label=incus-" + lts + ",codename=${distro_codename}\";\n};\n"
	if !strings.HasSuffix(string(conf), "\n"+want) {
		t.Errorf("the file holds\n%s\nwant it to end\n%s", conf, want)
	}
}
