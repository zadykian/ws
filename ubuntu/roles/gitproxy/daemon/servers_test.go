package daemon

import (
	"strings"
	"testing"
)

// A table gives its URL with no trailing slash, the key of that URL, and its username, token by
// default.
func TestParseServers(t *testing.T) {
	t.Parallel()
	got, err := ParseServers([]byte(`
["https://b.example/group/"]
token = "made-up-b"
["https://a.example:8443"]
token = "made-up-a"
username = "me"
proactive_auth = true
`))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range got {
		lines = append(lines, s.Key+" "+s.URL.String()+" "+s.Username+" "+s.Token)
	}
	want := "a.example_8443 https://a.example:8443 me made-up-a\nb.example_group https://b.example/group token made-up-b"
	if strings.Join(lines, "\n") != want {
		t.Errorf("got %q, want %q", lines, want)
	}
}

// A bad table is refused, and the error holds no token and no URL.
func TestParseServersRefuses(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{ //nolint:gosec // G101: made-up values of a test
		"unknown key":   "[\"https://a.example\"]\ntoken = \"made-up-t\"\npassword = \"made-up-p\"\n",
		"not TOML":      "[\"https://a.example\"\ntoken = \"made-up-t\"\n",
		"http":          "[\"http://a.example\"]\ntoken = \"made-up-t\"\n",
		"a user":        "[\"https://u:made-up-p@a.example\"]\ntoken = \"made-up-t\"\n",
		"a query":       "[\"https://a.example/?made-up-q\"]\ntoken = \"made-up-t\"\n",
		"no token":      "[\"https://a.example\"]\nusername = \"me\"\n",
		"a spaced word": "[\"https://a.example\"]\ntoken = \"made-up t\"\n",
		"one key":       "[\"https://a.example:8443\"]\ntoken = \"made-up-t\"\n[\"https://a.example/8443\"]\ntoken = \"made-up-t\"\n",
		"GitHub's key":  "[\"https://github.com\"]\ntoken = \"made-up-t\"\n",
		"GitHub's /":    "[\"https://github.com/\"]\ntoken = \"made-up-t\"\n",
		"a gist's /":    "[\"https://gist.github.com/\"]\ntoken = \"made-up-t\"\n",
		"one key by /":  "[\"https://a.example/x\"]\ntoken = \"made-up-t\"\n[\"https://a.example/x/\"]\ntoken = \"made-up-t\"\n",
	} {
		_, err := ParseServers([]byte(text))
		if err == nil {
			t.Errorf("%s: parsed", name)
			continue
		}
		for _, v := range []string{"made-up", "a.example", "8443", "github.com"} {
			if strings.Contains(err.Error(), v) {
				t.Errorf("%s: the error %q holds %q", name, err, v)
			}
		}
	}
}

// Two URLs of one key are refused by the key, not by an earlier check of a URL.
func TestParseServersRefusesOneKey(t *testing.T) {
	t.Parallel()
	_, err := ParseServers([]byte("[\"https://a.example:8443\"]\ntoken = \"made-up-t\"\n[\"https://a.example/8443\"]\ntoken = \"made-up-t\"\n"))
	if err == nil || !strings.Contains(err.Error(), "give one key") {
		t.Errorf("got %v, want the error of one key", err)
	}
}
