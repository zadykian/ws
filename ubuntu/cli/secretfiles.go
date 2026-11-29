package cli

import (
	"slices"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
	"github.com/zadykian/ws/ubuntu/roles/git"
)

// secretInputs names each of mise's secret inputs that a role's mise.secrets.toml or
// mise.keeper.toml declares. An input's name is its variable's too, which the secrets task's fnox
// sets in the run's env. The server's machine drops each from every command but ws's own
// (SecretInputs, kind.Env.Hidden), so that an installer the run fetches never sees a value.
// TestSecretInputsAreTheHiddenList holds the list to the files, and so the names that ws reads,
// devtools', git's and ikeward's, to theirs.
var secretInputs = []string{"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", devtools.TokenVar, git.TokensVar,
	ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar}

// SecretInputs returns the secret inputs, which the server's machine drops from the env of every
// command it starts (local.OSMachine.Hidden).
func SecretInputs() []string { return slices.Clone(secretInputs) }

// secretsTask is the mise task that gives the inputs their values, mise-tasks/secrets of the side's
// run directory. ws reads an input from the run's env in its run alone (enginecli.Env.TaskEnv).
const secretsTask = "secrets"
