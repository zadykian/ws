package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
	"github.com/zadykian/ws/ubuntu/values"
)

// taskSpecs loads the host's specs as the secrets task's run does: the side hides the inputs, and
// lookup gives their values.
func taskSpecs(t *testing.T, m *effecttest.Machine, lookup func(string) (string, bool)) map[string]step.Step {
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath,
		Hidden: secretInputs, LookupEnv: lookup, ToolsFiles: hostSide("").ToolsFiles}
	units, err := kind.Load(e, enginecli.SideRoles(os.DirFS(rolesDir), "mise.host.toml"))
	if err != nil {
		t.Fatalf("the host's specs: %v", err)
	}
	steps := map[string]step.Step{}
	for _, u := range units {
		steps[u.Name] = u.Step
	}
	return steps
}

// The task's run seals the App's key and git's tokens for the host's services, by
// the host's key where there is no TPM. A run outside the task reads no input and seals nothing.
func TestHostSealsItsInputsInTheTasksRun(t *testing.T) {
	t.Parallel()
	inputs := map[string]string{"WS_GITHUB_APP_PRIVATE_KEY": "made-up-key", "WS_GIT_TOKENS": ""}
	task := func(name string) (string, bool) { v, ok := inputs[name]; return v, ok }
	none := func(string) (string, bool) { return "", false }
	for _, tc := range []struct {
		name   string
		lookup func(string) (string, bool)
		want   []string
	}{
		{"task", task, []string{"seal WS_GITHUB_APP_PRIVATE_KEY as /etc/credstore.encrypted/ws-github-app-private-key, by the key host"}},
		{"outside", none, nil},
	} {
		steps := taskSpecs(t, effecttest.NewMachine(), tc.lookup)
		got, err := planned(t, steps, "credential/ws-github-app-private-key")
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: plan = %q, %v; want %q", tc.name, got, err, tc.want)
		}
		if got, err := planned(t, steps, "credential/ws-git-tokens"); err != nil || got != nil {
			t.Errorf("%s: an empty WS_GIT_TOKENS plans %q, %v; want none", tc.name, got, err)
		}
	}
}

// The timer's run goes through the host's setup in place, so that it never moves the tree, and
// waits for the clone. journald drops a line of its with a token's shape by the collector's
// patterns.
func TestSecretsKeyFetchRunsTheHostsSetupByTheCollectorsFilter(t *testing.T) {
	t.Parallel()
	service, err := os.ReadFile("../roles/secrets/files/ws-secrets-fetch.service")
	if err != nil {
		t.Fatal(err)
	}
	collector, err := os.ReadFile("../roles/otelcol/files/tokens.conf")
	if err != nil {
		t.Fatal(err)
	}
	lines := func(text []byte, prefix string) []string {
		var got []string
		for line := range strings.Lines(string(text)) {
			if strings.HasPrefix(line, prefix) {
				got = append(got, strings.TrimSuffix(line, "\n"))
			}
		}
		return got
	}
	if got, want := lines(service, "LogFilterPatterns="), lines(collector, "LogFilterPatterns="); len(got) != 5 || !slices.Equal(got, want) {
		t.Errorf("the service denies %q, want the collector's %q", got, want)
	}
	for prefix, want := range map[string][]string{
		"ExecStart=":           {"ExecStart=/usr/local/bin/ws ubuntu host setup --in-place --secrets --cut-work"},
		"Environment=":         {"Environment=WS_SECRETS_IF_MOVED=1", "Environment=HOME=/root"},
		"ConditionPathExists=": {"ConditionPathExists=" + secrets.FleetCred},
	} {
		if got := lines(service, prefix); !slices.Equal(got, want) {
			t.Errorf("the service's %q, want %q", got, want)
		}
	}
}

// The App's key is a PEM of several lines, which the seal keeps. systemd-creds gets it whole on
// stdin, and a credential that opens to it whole plans nothing.
func TestHostSealsTheAppsKeyWholeWithItsNewlines(t *testing.T) {
	t.Parallel()
	const pem = "made-up-line-1\nmade-up-line-2\nmade-up-line-3"
	const sealed = "/etc/credstore.encrypted/ws-github-app-private-key"
	lookup := func(name string) (string, bool) { return pem, name == "WS_GITHUB_APP_PRIVATE_KEY" }
	m := effecttest.NewMachine()
	m.Results["systemd-creds encrypt --with-key=host --name=ws-github-app-private-key - -"] = effecttest.Result{Out: []byte("sealed")}
	steps := taskSpecs(t, m, lookup)
	s := steps["credential/ws-github-app-private-key"]
	p, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Inputs, []string{pem}) {
		t.Errorf("systemd-creds took %q on stdin, want the PEM whole", m.Inputs)
	}
	m.Results["systemd-creds decrypt --name=ws-github-app-private-key --newline=no "+sealed+" -"] = effecttest.Result{Out: []byte(pem)}
	if got, err := planned(t, steps, "credential/ws-github-app-private-key"); err != nil || got != nil {
		t.Errorf("a credential that opens to the PEM plans %q, %v; want none", got, err)
	}
}
