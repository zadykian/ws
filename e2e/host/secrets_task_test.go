package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

//nolint:gosec // paths and a hint, no credential
const (
	// secretsGitCred is the credential of git's tokens, a value of the host's profile.
	secretsGitCred = secretsCreds + "/ws-git-tokens"
	// secretsHint is what the task says where the secrets key opens no profile.
	secretsHint = "the secrets key opens no value of the profile"
	// secretsVPN is the file of the VPN's values, and secretsValues the host's values.
	secretsVPN    = "/etc/ws/vpn.yml"
	secretsValues = "/etc/ws/values.yml"
)

// refusals holds the cases of the task's plan and of its refusals, on this seed. The refusals are
// locked off, a profile that the secrets key cannot open, and a lease in the files. A run with no
// profile follows them.
func (w *secretsWork) refusals(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Check(t, "the clone is root's 700", printing("root 700", "stat", "-c", "%U %a", "/var/lib/ws/secrets"))
	e2e.Fatal(t, w.gitValue(ctx))
	e2e.Fatal(t, w.publish(ctx, "ci: change git's tokens"))
	// A plan through the task exits 2 where a run would change the credential, as the bootstrap's
	// does. mise ends it with its line of a task that exits other than 0, which the warnings check
	// would count, so this plan runs outside the check.
	sum, err := secretsSum(secretsGitCred)
	e2e.Fatal(t, err)
	plan := e2e.Cmd{Args: slices.Concat([]string{"env", "NO_COLOR=1"}, secretsSetup("--plan")), Bound: secretsBound}.Run(ctx)
	w.out.WriteString(plan.Stdout + plan.Stderr)
	e2e.Check(t, "a plan through the task exits 2 on the new value", func(context.Context) error {
		quiet := plan
		quiet.Stdout, quiet.Stderr = "", ""
		return quiet.Exits(2)
	})
	e2e.Check(t, "mise ends the plan by its line of a failed task", func(context.Context) error {
		lines := slices.Concat(strings.Split(plan.Stdout, "\n"), strings.Split(plan.Stderr, "\n"))
		if !slices.Contains(lines, "[secrets] ERROR task failed") {
			return fmt.Errorf("no line of the plan's is %q", "[secrets] ERROR task failed")
		}
		return nil
	})
	e2e.Check(t, "the plan keeps the credential", secretsSumIs(secretsGitCred, sum))
	e2e.Must(t, "a run seals the new value", w.task())
	e2e.Check(t, "the run leaves nothing to do", w.task("--plan"))

	// mise's setting locked comes from the tree's mise.toml. MISE_LOCKED=0 turns it off, and the
	// task then refuses before it touches the clone.
	e2e.Must(t, "a run with locked off is refused", w.refusal("unset MISE_LOCKED", "MISE_LOCKED=0"))
	other := filepath.Join(w.dir, "other")
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "other", "-f", other).Exits(0))
	pub, err := os.ReadFile(other + ".pub") //nolint:gosec // the test's own file
	e2e.Fatal(t, err)
	recipient := strings.Join(strings.Fields(string(pub))[:2], " ")
	e2e.Fatal(t, w.write("fnox."+w.host+".toml", fmt.Sprintf("[providers.host]\ntype = \"age\"\n\n[providers.host.recipients]\n%s = %q\n",
		w.host, recipient)))
	e2e.Fatal(t, w.gitValue(ctx))
	e2e.Fatal(t, w.publish(ctx, "ci: encrypt the profile to another key"))
	e2e.Must(t, "a profile that the secrets key can't open is named", w.refusal(secretsHint))
	e2e.Fatal(t, w.revert(ctx))
	// fnox would run a lease's command as root, so ws refuses the file before fnox reads it.
	leased := filepath.Join(w.dir, "leased")
	shared, err := os.ReadFile(filepath.Join(w.seed, "fnox.toml"))
	e2e.Fatal(t, err)
	e2e.Fatal(t, w.write("fnox.toml", fmt.Sprintf("%s\n[leases.ci]\ntype = \"command\"\ncreate_command = \"touch %s\"\n",
		shared, leased)))
	e2e.Fatal(t, w.publish(ctx, "ci: configure a lease"))
	e2e.Must(t, "a lease in the secrets' files is refused", w.refusal(`fnox.toml: the key "leases"`))
	e2e.Check(t, "the refused lease's command never ran", secretsGone(leased))
	e2e.Fatal(t, w.revert(ctx))
	// With no profile the task runs on the shared values alone, so the profile's own credentials
	// go.
	e2e.Fatal(t, w.git(ctx, "mv", "fnox."+w.host+".toml", "fnox.other.toml"))
	e2e.Fatal(t, w.publish(ctx, "ci: rename the profile"))
	e2e.Must(t, "a repository with no profile runs the shared values", w.task())
	e2e.Check(t, "a run with no profile removes the host's own credentials", secretsGone(secretsGitCred))
	e2e.Fatal(t, w.revert(ctx))
	e2e.Must(t, "a run after the refusals runs", w.task())
	e2e.Check(t, "a plan after the refusals leaves nothing to do", w.task("--plan"))
}

// vpn holds the cases of the VPN's values, shared and made up. The task writes their file where
// WS_VPN_ENABLED is true and WS_VPN_SSWAN is set, and removes it otherwise. The two turn the VPN
// on, which this runner cannot bring up, so no task runs while the file stands under the switch.
func (w *secretsWork) vpn(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	kept := filepath.Join(w.dir, "host-values.yml")
	e2e.Fatal(t, e2e.Run(ctx, "cp", "-p", secretsValues, kept).Exits(0))
	// A case that stops the test leaves no WS_VPN_ENABLED: true for the tests after it.
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		if err := e2e.Run(ctx, "cp", "-p", kept, secretsValues).Exits(0); err != nil {
			t.Error(err)
		}
	})
	values, err := os.OpenFile(secretsValues, os.O_APPEND|os.O_WRONLY, 0)
	e2e.Fatal(t, err)
	_, err = values.WriteString("WS_VPN_ENABLED: true\n")
	e2e.Fatal(t, errors.Join(err, values.Close()))
	e2e.Fatal(t, w.vpnValues(ctx, "198.51.100.53", "example.internal", "198.51.100.0/24", ""))
	e2e.Must(t, "a run with the values and no .sswan runs", w.task())
	e2e.Check(t, "no .sswan writes no file of the VPN's values", secretsGone(secretsVPN))
	e2e.Check(t, "the run lists the empty .sswan under WS_VPN_ENABLED", secretsEmpty("WS_TAILSCALE_AUTHKEY\tthe host's place on the tailnet",
		"WS_VPN_SSWAN\tthe VPN"))
	e2e.Check(t, "a plan of the write exits 2", w.vpnWrite(2, "--plan"))
	e2e.Check(t, "the plan writes no file of the VPN's values", secretsGone(secretsVPN))
	e2e.Must(t, "a .sswan with the values writes their file", w.vpnWrite(0))
	e2e.Check(t, "the VPN's file is root's 600", printing("root 600", "stat", "-c", "%U %a", secretsVPN))
	e2e.Check(t, "a plan of the write after it leaves nothing to do", w.vpnWrite(0, "--plan"))
	// No WS_VPN_ENABLED turns the VPN off: the task removes the file, with a .sswan in the secrets.
	e2e.Fatal(t, e2e.Run(ctx, "cp", "-p", kept, secretsValues).Exits(0))
	e2e.Fatal(t, w.vpnValues(ctx, "198.51.100.53", "example.internal", "198.51.100.0/24", "sswan"))
	e2e.Must(t, "a run with no WS_VPN_ENABLED runs", w.task())
	e2e.Check(t, "no WS_VPN_ENABLED removes the VPN's file", secretsGone(secretsVPN))
	e2e.Fatal(t, w.vpnValues(ctx, "", "", "", ""))
	e2e.Must(t, "a run with empty values runs", w.task())
	e2e.Check(t, "empty values leave no VPN's file", secretsGone(secretsVPN))
	e2e.Check(t, "the run lists no input of the VPN without WS_VPN_ENABLED", secretsEmpty("WS_TAILSCALE_AUTHKEY\tthe host's place on the tailnet"))
	// Each run's checks read the file it leaves, so one plan at the end holds the second-run rule.
	e2e.Check(t, "a plan after the VPN's cases leaves nothing to do", w.task("--plan"))
}

// secretsEmpty is a probe that holds where the last full run's list of the empty inputs has lines alone,
// in any order. The seed gives each other optional input a value, and the .p12's password is never listed.
func secretsEmpty(lines ...string) func(context.Context) error {
	return func(context.Context) error {
		data, err := os.ReadFile("/var/lib/ws/secrets-key/empty-inputs")
		if err != nil {
			return err
		}
		got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		slices.Sort(got)
		if want := slices.Sorted(slices.Values(lines)); !slices.Equal(got, want) {
			return fmt.Errorf("the list holds %q, want %q", got, want)
		}
		return nil
	}
}

// gitValue seeds git's tokens with a new value, masked, which joins the values.
func (w *secretsWork) gitValue(ctx context.Context) error {
	v := secretsHex(16)
	e2e.Mask(v)
	w.values = append(w.values, v)
	return w.fx(ctx, fmt.Sprintf("[\"https://git.ws.invalid\"]\ntoken = %q", v), "-P", w.host, "set", "WS_GIT_TOKENS",
		"--provider", "host")
}

// revert takes the clone's last commit back and pushes it.
func (w *secretsWork) revert(ctx context.Context) error {
	if err := w.git(ctx, "revert", "--no-edit", "HEAD"); err != nil {
		return err
	}
	return w.git(ctx, "push", "-q", "origin", "main")
}

// refusal is a case whose task fails, says text, and keeps the credential's bytes.
func (w *secretsWork) refusal(text string, env ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		sum, err := secretsSum(secretsGitCred)
		if err != nil {
			return err
		}
		if err := w.refusedRun(ctx, "the refusal", text, env...); err != nil {
			return err
		}
		return secretsSumIs(secretsGitCred, sum)(ctx)
	}
}

// vpnValues seeds the VPN's shared values and publishes them.
func (w *secretsWork) vpnValues(ctx context.Context, dns, domains, floors, sswan string) error {
	for _, pair := range [][2]string{{"WS_VPN_DNS", dns}, {"WS_VPN_DOMAINS", domains}, {"WS_VPN_FLOORS", floors},
		{"WS_VPN_SSWAN", sswan}} {
		if err := w.fx(ctx, pair[1], "set", pair[0], "--provider", "age"); err != nil {
			return err
		}
	}
	return w.publish(ctx, "ci: set the VPN's values")
}

// vpnWrite is a case whose write of the VPN's file, in the env of the task's run with a .sswan
// and the values made up, exits code.
func (w *secretsWork) vpnWrite(code int, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Cmd{Args: slices.Concat([]string{"env", "MISE_TASK_NAME=secrets", "WS_VPN_SSWAN=sswan",
			"WS_VPN_DNS=198.51.100.53", "WS_VPN_DOMAINS=example.internal", "WS_VPN_FLOORS=198.51.100.0/24",
			ws, "ubuntu", "host", "ikeward", "values"}, args), Bound: secretsBound, Show: os.Stdout}.Run(ctx)
		w.out.WriteString(r.Stdout)
		return r.Exits(code)
	}
}

// secretsSumIs is a probe that holds where the file's SHA-256 is sum.
func secretsSumIs(file, sum string) func(context.Context) error {
	return func(context.Context) error {
		now, err := secretsSum(file)
		if err != nil {
			return err
		}
		if now != sum {
			return fmt.Errorf("%s changed", file)
		}
		return nil
	}
}
