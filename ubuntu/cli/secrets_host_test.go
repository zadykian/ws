package cli

import (
	"os"
	"slices"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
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
		Hidden: secretInputs, LookupEnv: lookup}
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

// The task's run seals the machine account's token and git's tokens for the host's services, by
// the key that the fact tpm picks. A run outside the task reads no input and seals nothing.
func TestHostSealsItsInputsInTheTasksRun(t *testing.T) {
	inputs := map[string]string{"WS_GITHUB_TOKEN": "made-up-token", "WS_GIT_TOKENS": ""}
	task := func(name string) (string, bool) { v, ok := inputs[name]; return v, ok }
	none := func(string) (string, bool) { return "", false }
	for _, tc := range []struct {
		name   string
		lookup func(string) (string, bool)
		want   []string
	}{
		{"task", task, []string{"seal WS_GITHUB_TOKEN as /etc/credstore.encrypted/ws-github-token, by the key host"}},
		{"outside", none, nil},
	} {
		steps := taskSpecs(t, effecttest.NewMachine(), tc.lookup)
		got, err := planned(t, steps, "credential/ws-github-token")
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: plan = %q, %v; want %q", tc.name, got, err, tc.want)
		}
		if got, err := planned(t, steps, "credential/ws-git-tokens"); err != nil || got != nil {
			t.Errorf("%s: an empty WS_GIT_TOKENS plans %q, %v; want none", tc.name, got, err)
		}
	}
}
