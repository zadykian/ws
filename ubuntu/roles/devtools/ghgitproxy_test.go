package devtools_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// hostsFile is gh's login of root, which holds no token.
const hostsFile = "/root/.config/gh/hosts.yml"

// gh sends each call to the socket of the guest's device to the host's git proxy, which the check
// reads back from gh.
func TestGHSocketIsThatOfTheGitProxy(t *testing.T) {
	t.Parallel()
	r := readRuns(t)["devtools-gh-socket"]
	want := []string{"env", "GH_TELEMETRY=0", "gh", "config", "set", "http_unix_socket", handles.GitProxyGH.Socket}
	if !slices.Equal(r.Command, want) || r.User != "root" {
		t.Errorf("command %q as %q, want %q as root", r.Command, r.User, want)
	}
	if len(r.Check) != 5 || r.Check[4] != handles.GitProxyGH.Socket {
		t.Fatalf("check %q, want a shell line given %s", r.Check, handles.GitProxyGH.Socket)
	}
	bin := t.TempDir()
	for answer, pass := range map[string]bool{handles.GitProxyGH.Socket: true, "": false, "/run/other.sock": false} {
		fake(t, bin, "gh", `[ "$GH_TELEMETRY" = 0 ] && [ "$*" = "config get http_unix_socket" ] && echo `+answer)
		if _, ok := script(t, r.Check, bin, r.Check[4]); ok != pass {
			t.Errorf("gh says %q: the check passes %v, want %v", answer, ok, pass)
		}
	}
}

// gh counts as logged in by a placeholder, which the git proxy drops for the host's token. Its user
// is the bot of the App that the git proxy acts as. It writes over a token, root's alone, and a
// second run changes nothing.
func TestGHHostsHoldThePlaceholderAlone(t *testing.T) {
	t.Parallel()
	for own, user := range map[string]string{"": "ws-author[bot]", "WS_REVIEW: {}\n": "ws-review[bot]"} {
		v, err := values.Parse([]byte(own))
		if err != nil {
			t.Fatal(err)
		}
		m := effecttest.NewMachine()
		m.Dirs["/root"], m.Dirs["/root/.config"], m.Dirs["/root/.config/gh"] = 0o700, 0o755, 0o755
		m.Files[hostsFile] = []byte("github.com:\n    oauth_token: dummy-old\n    user: ws-author[bot]\n")
		u := rolestest.Unit(t, rolestest.UnitsOn(t, m, kind.Env{Data: v}, role(t)), "file/devtools-gh-hosts")
		p := rolestest.Plan(t, u)
		for _, c := range p.Changes {
			if strings.Contains(fmt.Sprint(c), "dummy-old") {
				t.Errorf("the plan shows the old token: %v", c)
			}
		}
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		got := string(m.Files[hostsFile])
		if strings.Contains(got, "dummy-old") || m.Modes[hostsFile] != 0o600 || m.Owners[hostsFile] != [2]int{} {
			t.Errorf("%s = %q, mode %o, owner %v; want the placeholder, root's, 600", hostsFile, got, m.Modes[hostsFile], m.Owners[hostsFile])
		}
		var hosts map[string]struct {
			Users map[string]struct {
				Token string `yaml:"oauth_token"`
			} `yaml:"users"`
			Token    string `yaml:"oauth_token"`
			User     string `yaml:"user"`
			Protocol string `yaml:"git_protocol"`
		}
		if err := yaml.Unmarshal([]byte(got), &hosts); err != nil {
			t.Fatal(err)
		}
		h := hosts["github.com"]
		if len(hosts) != 1 || h.Token != "ws-git-proxy" || h.User != user || h.Protocol != "https" ||
			len(h.Users) != 1 || h.Users[user].Token != "ws-git-proxy" {
			t.Errorf("own values %q: hosts = %+v, want github.com's login of %s by ws-git-proxy alone", own, hosts, user)
		}
		if got := rolestest.Changes(t, u); got != nil {
			t.Errorf("own values %q: second plan = %q, want none", own, got)
		}
	}
}

// gh's settings come first, and its login after them.
func TestGHLoginFollowsItsSettings(t *testing.T) {
	t.Parallel()
	_, us := units(t)
	names := kind.Names(us)
	chain := []string{"state/devtools-gh-telemetry", "state/devtools-gh-socket", "file/devtools-gh-hosts"}
	for i := 1; i < len(chain); i++ {
		if a, b := slices.Index(names, chain[i-1]), slices.Index(names, chain[i]); a < 0 || b < a {
			t.Errorf("order %q: want %s before %s", names, chain[i-1], chain[i])
		}
	}
}

// mise reads no token from gh's login, whose placeholder GitHub would refuse.
func TestMiseReadsNoTokenOfGHs(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("mise.guest.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Settings struct {
			GitHub map[string]any `toml:"github"`
		} `toml:"settings"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.Settings.GitHub["gh_cli_tokens"]; !ok || got != false {
		t.Errorf("settings.github.gh_cli_tokens = %v, want false", got)
	}
}
