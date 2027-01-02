package kind

import (
	"strings"
	"testing"
)

func TestEachPinnedKindRefusesAnUncheckedPin(t *testing.T) {
	t.Parallel()
	sum := strings.Repeat("a", 64)
	fields := []string{"version = \"1\"\n", "url = \"https://x/a\"\n", "sha256 = { all = \"" + sum + "\" }\n"}
	const lacks = "a pin takes a version, a url and a sha256"
	pins := map[string]string{
		"version = \"\"\n" + fields[1] + fields[2]:                                      lacks,
		fields[0] + "url = \"\"\n" + fields[2]:                                          lacks,
		fields[0] + fields[1] + "sha256 = {}\n":                                         lacks,
		fields[0] + "url = \"http://x/a\"\n" + fields[2]:                                "is no https URL",
		fields[0] + fields[1] + "sha256 = { all = \"\" }\n":                             "sha256 of all is not 64 lowercase hex digits",
		fields[0] + fields[1] + "sha256 = { all = \"" + strings.ToUpper(sum) + "\" }\n": "sha256 of all is not 64 lowercase hex digits",
		strings.Join(fields, ""):                                                        "",
	}
	for name, head := range map[string]string{
		"binary": "[binary.x]\npath = \"/usr/local/bin/x\"\n",
		"deb":    "[deb.x]\npackage = \"x\"\n",
		"tree":   "[tree.x]\npath = \"/opt/x\"\n[[tree.x.archive]]\n",
	} {
		for pin, want := range pins {
			e, _, _, _ := testEnv()
			_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": head + pin}))
			if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
				t.Errorf("%s: load of\n%s= %v, want %q", name, pin, err, want)
			}
		}
	}
}
