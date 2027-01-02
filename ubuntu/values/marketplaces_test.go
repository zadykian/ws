package values

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/claudecfg"
)

// A source keeps each key that claude takes beside the repository's. A ref keeps its text where YAML
// alone would read a number or a date.
func TestMarketplacesKeepClaudesSourceObject(t *testing.T) {
	t.Parallel()
	v, err := Parse([]byte(`WS_CLAUDE_MARKETPLACES:
  acme-plugins: {source: git, url: https://git.example.test/team/plugins.git, ref: 1.10, path: p/m.json}
  other: {source: github, repo: o/r, ref: 2027-01-01}
`))
	want := Marketplaces{
		"acme-plugins": {Source: "git", URL: "https://git.example.test/team/plugins.git", Ref: "1.10", Path: "p/m.json"},
		"other":        {Source: "github", Repo: "o/r", Ref: "2027-01-01"},
	}
	if err != nil || !reflect.DeepEqual(v.Claude.Marketplaces, want) {
		t.Errorf("marketplaces = %v, %v; want %v", v.Claude.Marketplaces, err, want)
	}
}

func TestMarketplacesRefuseWhatSetupCannotFind(t *testing.T) {
	t.Parallel()
	const noSource, noName = "WS_CLAUDE_MARKETPLACES.acme has no source that ws takes", "WS_CLAUDE_MARKETPLACES names"
	for entry, want := range map[string]string{
		"acme: {source: directory, path: /srv/plugins}":           noSource,
		"acme: {source: url, url: https://x.test/m}":              noSource,
		"acme: {source: git, repo: o/r}":                          noSource,
		"acme: {source: git, url: https://x.test/m.git, repo: o}": noSource,
		"acme: {source: github, repo: o/r, branch: dev}":          "field branch not found",
		"acme: {source: github, repo: o/r, ref: [v1]}":            "cannot unmarshal",
		"acme: {source: github, repo: ''}":                        noSource,
		"acme: {url: https://x.test/m.git}":                       noSource,
		"acme:":                                                   noSource,
		"../acme: {source: github, repo: o/r}":                    noName,
		"'a\"b': {source: github, repo: o/r}":                     noName,
		claudecfg.Toolkit + ": {source: github, repo: o/r}":       noName + " zadykian, which is the toolkit's own",
	} {
		if _, err := Parse([]byte("WS_CLAUDE_MARKETPLACES:\n  " + entry + "\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error that holds %q", entry, err, want)
		}
	}
}
