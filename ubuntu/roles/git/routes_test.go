package git

import (
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
)

const serversPath = "/etc/ws/git-proxy/git-servers.toml"

// twoServers is the host's file of git's servers, as gitproxy.Servers writes it.
const twoServers = `[[server]]
url = 'https://b.example'
key = 'b.example'
username = 'token'

[[server]]
url = 'https://a.example/x'
key = 'a.example_x'
username = 'me'
`

// routesFixture is a machine whose servers file holds text, where text is not empty, and the
// Routes of the account ws on it.
func routesFixture(text string) (*effecttest.Machine, Routes) {
	m := effecttest.NewMachine()
	if text != "" {
		m.Files[serversPath] = []byte(text)
	}
	m.Results["git config --file /etc/ws/routes.gitconfig.ws-check --name-only --list"] = effecttest.Result{}
	a := account.Account{User: account.User{Name: "ws", Home: "/home/ws"}, UID: 1000, GID: 1000}
	return m, Routes{M: m, A: a}
}

func applyRoutes(t *testing.T, r Routes) []string {
	changes, err := r.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, c := range changes {
		shown = append(shown, c.String())
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return shown
}

// Each server's URL goes to the git proxy's route of its key, and no section names a program.
func TestRoutesLeadEachServerToTheGitProxy(t *testing.T) {
	t.Parallel()
	m, r := routesFixture(twoServers)
	applyRoutes(t, r)
	want, err := os.ReadFile("testdata/routes.gitconfig")
	got := m.Files[routesPath]
	if err != nil || string(got) != string(want) {
		t.Errorf("routes.gitconfig = %q (%v), want the role's rendering", got, err)
	}
	if strings.Contains(string(got), "[credential") || m.Modes[routesPath] != 0o644 || m.Owners[routesPath] != [2]int{} {
		t.Errorf("routes.gitconfig = %q, mode %o, owner %v; want no program, root's at 644", got, m.Modes[routesPath], m.Owners[routesPath])
	}
	if again := applyRoutes(t, r); again != nil {
		t.Errorf("second plan = %q, want none", again)
	}
}

func TestRoutesFollowTheFileWhole(t *testing.T) {
	t.Parallel()
	m, r := routesFixture(twoServers)
	applyRoutes(t, r)
	m.Files[serversPath] = []byte(twoServers[strings.Index(twoServers, "\n\n")+2:])
	applyRoutes(t, r)
	if cfg := string(m.Files[routesPath]); strings.Contains(cfg, "b.example") || !strings.Contains(cfg, "insteadOf = https://a.example/x/\n") {
		t.Errorf("routes.gitconfig = %q, want a.example/x's route alone", cfg)
	}
	delete(m.Files, serversPath)
	if got := applyRoutes(t, r); len(got) != 1 {
		t.Errorf("plan = %q, want the removal", got)
	}
	if _, ok := m.Files[routesPath]; ok {
		t.Error("routes.gitconfig stays without the servers file")
	}
}

func TestRoutesWithoutTheFileChangeNothing(t *testing.T) {
	t.Parallel()
	_, r := routesFixture("")
	if got := applyRoutes(t, r); got != nil {
		t.Errorf("plan = %q", got)
	}
}

// A URL with a quote would break its line, and one with a # or a ; would cut it short. A key off its
// form would break the git proxy's route.
func TestRoutesRefuseABadServerBeforeWriting(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"[[server]]\nurl = 'https://a.example/\"x'\nkey = 'a.example_x'\n",
		"[[server]]\nurl = 'https://a.example/x;y'\nkey = 'a.example_x'\n",
		"[[server]]\nurl = 'https://a.example/x#y'\nkey = 'a.example_x'\n",
		"[[server]]\nurl = 'https://a.example/x'\nkey = 'a/x'\n",
		"[[server]]\nurl = 'https://a.example/x'\nkey = 'a.example_x'\ntoken = 'x'\n",
		"[[server]]\nurl = 'http://a.example/x'\nkey = 'a.example_x'\n",
	} {
		m, r := routesFixture(text)
		if _, err := r.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), serversPath) {
			t.Errorf("%q: plan = %v, want a refusal that names the file", text, err)
		}
		if _, ok := m.Files[routesPath]; ok {
			t.Errorf("%q: routes.gitconfig was written", text)
		}
	}
}
