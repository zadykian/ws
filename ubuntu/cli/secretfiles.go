package cli

import (
	"slices"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
)

// secretInputs names each of mise's secret inputs that a role's mise.secrets.toml declares, for the
// host. An input's name is its variable's too, which the host's secrets task's fnox sets in the
// run's env. The server's machine (SecretInputs, kind.Env.Hidden) drops each from the env of every
// command but ws's own. An installer the run fetches then finds no value in its env to log or pass
// on. As root, it may still read ws's own env in /proc, and mise's.
// TestSecretInputsAreTheHiddenList holds the list to the files, and so the names that ws reads,
// gitproxy's, git's, ikeward's and tailscale's, to theirs.
var secretInputs = []string{"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", gitproxy.AppKeyVar, git.TokensVar,
	ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar, tailscale.AuthKeyVar}

// SecretInputs returns the secret inputs, which the server's machine drops from the env of every
// command it starts (local.OSMachine.Hidden).
func SecretInputs() []string { return slices.Clone(secretInputs) }

// secretsTask is the mise task that gives the inputs their values, mise-tasks/secrets of the host's
// run directory. ws reads an input from the run's env in its run alone (enginecli.Env.TaskEnv).
const secretsTask = "secrets"
