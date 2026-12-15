package cli

import (
	"slices"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	"github.com/zadykian/ws/ubuntu/roles/notify"
	"github.com/zadykian/ws/ubuntu/roles/review"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
)

// secretInputs names each of mise's secret inputs that a role's mise.secrets.toml declares for the
// host, as TestSecretInputsAreTheHiddenList holds it. An input's name is its variable's, which the
// host's secrets task sets in the run's env. The server's machine drops each from the env of every
// command but ws's own. An installer that the run fetches finds no value to log or pass on. As
// root, it may still read ws's own env in /proc, and mise's.
var secretInputs = []string{"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", gitproxy.AppKeyVar, gitproxy.ReviewAppKeyVar, review.TokenVar, git.TokensVar,
	ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar, ikewardinstall.DNSVar,
	ikewardinstall.DomainsVar, ikewardinstall.FloorsVar, tailscale.AuthKeyVar,
	notify.TokenVar, notify.ChatVar}

// SecretInputs returns the secret inputs, which the server's machine drops from the env of every
// command it starts (local.OSMachine.Hidden).
func SecretInputs() []string { return slices.Clone(secretInputs) }

// secretsTask is the mise task that gives the inputs their values, mise-tasks/secrets of the host's
// run directory. ws reads an input from the run's env in its run alone (enginecli.Env.TaskEnv).
const secretsTask = "secrets"
