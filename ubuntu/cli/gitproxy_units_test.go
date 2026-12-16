package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The git proxies stand, with their credentials and servers, before the guests' setups, which clone
// through them, and after the agents' keys, whose `/run/ws/guests` they need.
func TestTheGitProxiesComeBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "state/sshagent-keys", "credential/ws-git-tokens", "file/gitproxy-socket")
	before(t, "credential/ws-git-tokens", "file/gitproxy-socket", "file/gitproxy-service", "state/gitproxy-guests")
	before(t, "state/gitproxy-guests", "state/gitproxy-credentials", "state/gitproxy-servers", "state/incus-guests")
}

// servers writes git-servers.toml in the secrets task's run alone, with no token.
func TestGitProxyServersWritesInTheTasksRunAlone(t *testing.T) {
	t.Parallel()
	tokens := "[\"https://git.example.org\"]\ntoken = \"made-up\"\n" //nolint:gosec // G101: a made-up value of a test
	for _, task := range []string{"", "secrets"} {
		m := effecttest.NewMachine()
		env := map[string]string{"MISE_TASK_NAME": task, "WS_GIT_TOKENS": tokens}
		p := enginecli.Env{Machine: m, Getenv: func(n string) string { return env[n] },
			LookupEnv: func(n string) (string, bool) { v, ok := env[n]; return v, ok }}
		c := newGitProxyCmd(p, &effecttest.Units{}, nil)
		c.SetArgs([]string{"servers"})
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		if err := c.Execute(); err != nil {
			t.Fatal(err)
		}
		text, written := m.Files["/etc/ws/git-proxy/git-servers.toml"]
		if written != (task == "secrets") || strings.Contains(string(text), "made-up") {
			t.Errorf("task %q: git-servers.toml %q, written %v", task, text, written)
		}
	}
}

func TestGitProxyGuestsStartsTheValuesGuestsSockets(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	u := &effecttest.Units{}
	run := func(args ...string) error {
		c := newGitProxyCmd(enginecli.Env{Machine: m}, u, nil)
		c.SetArgs(append([]string{"guests"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	if err := run("--check"); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "ws-git-proxy@lab.socket") {
		t.Fatalf("guests --check = %v, want lab's socket due", err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if err := run("--check"); err != nil {
		t.Errorf("guests --check after a run = %v, want nothing due", err)
	}
}
