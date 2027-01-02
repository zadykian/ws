package host

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

var (
	// secretsKeygen is age-keygen, which the step builds from go.sum's module.
	secretsKeygen = flag.String("age-keygen", "", "age-keygen, which makes the fleet key, for TestSecretsKey")
	// secretsGuest is e2e/guest's test binary for linux/amd64.
	secretsGuest = flag.String("guest", "", "e2e/guest's test binary, which TestSecretsKey runs in main")
)

//nolint:gosec // paths, no credential
const (
	// secretsLocal points the secrets task at the stand-in repository.
	secretsLocal = "/opt/ws/mise.local.toml"
	// secretsUnit is the timer's service, which runs the task.
	secretsUnit = "ws-secrets-fetch.service"
	// secretsInMain is where main holds e2e/guest's test binary.
	secretsInMain = "/root/e2e-guest"
)

// TestSecretsKey checks the fleet key and the secrets task, on a bare repository on disk that
// stands in for GitHub's. Its values are made up, and no output of the task's may hold one. It runs
// in the job secrets, after TestCases's part second, as root on the host. Its cases share one machine, and t.Setenv keeps it
// from running in parallel.
func TestSecretsKey(t *testing.T) {
	e2e.Gate(t)
	if *secretsKeygen == "" || *secretsGuest == "" {
		e2e.Fatal(t, errors.New("-age-keygen and -guest name the binaries that the cases run"))
	}
	t.Setenv("HOME", "/root")
	w := secretsSeed(t)
	w.key(t)
	w.leaks(t)
}

// key holds the cases of the fleet key, of the DNS token, of the task's runs and of a credential
// that does not open.
func (w *secretsWork) key(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	fleetKey := func(ctx context.Context) e2e.Result {
		return e2e.Cmd{Args: []string{ws, "ubuntu", "host", "secrets-key", "fleet"},
			Stdin: strings.NewReader(w.seeded.fleet + "\n")}.Run(ctx)
	}
	// Enroll sends the fleet key after the first setup, the identity on standard input alone.
	e2e.Must(t, "the fleet key seals", func(ctx context.Context) error { return secretsHidden(fleetKey(ctx)) })
	e2e.Must(t, "the fleet key sent again is unchanged", func(ctx context.Context) error {
		r := fleetKey(ctx)
		if err := secretsHidden(r); err != nil {
			return err
		}
		if !strings.Contains("\n"+r.Stdout, "\nthe fleet key is unchanged\n") {
			return errors.New("no line says the fleet key is unchanged")
		}
		return nil
	})
	// The job runs no Caddy case, so the swap waits for staging's certificate first. Under the
	// made-up token below, Caddy would never get it.
	e2e.Fatal(t, e2e.Poll(ctx, certBound, e2e.Step, ran(ws, "ubuntu", "host", "caddy", "certificate")))
	// The DNS token alone may not stay empty: the task names it and changes nothing. A made-up
	// one, of Cloudflare's form, then takes the place of the job's, so Caddy renews nothing after
	// this step.
	before, err := secretsSums()
	e2e.Fatal(t, err)
	e2e.Must(t, "an empty DNS token fails the run, which names it and its page", func(ctx context.Context) error {
		r := e2e.Cmd{Args: secretsSetup(), Bound: secretsBound}.Run(ctx)
		w.out.WriteString(r.Stdout + r.Stderr)
		if err := r.Refused(); err != nil {
			return fmt.Errorf("an empty DNS token: the run ran: %w", err)
		}
		if !regexp.MustCompile(`the input WS_DNS_TOKEN is empty: .*ubuntu/runbook.md#the-dns-token`).MatchString(r.Stdout + r.Stderr) {
			return errors.New("the run names neither the input WS_DNS_TOKEN nor its page")
		}
		return nil
	})
	e2e.Check(t, "the refused run keeps the fleet key and the credentials", secretsKept(before))
	e2e.Check(t, "the refused run leaves Caddy up", ran("systemctl", "is-active", "--quiet", "caddy.service"))
	dnsToken := secretsHex(20)
	e2e.Mask(dnsToken)
	w.values = append(w.values, dnsToken)
	e2e.Fatal(t, w.fx(ctx, dnsToken, "set", "WS_DNS_TOKEN", "--provider", "age"))
	e2e.Fatal(t, w.git(ctx, "commit", "-q", "-a", "-m", "ci: set the DNS token"))
	e2e.Fatal(t, w.git(ctx, "push", "-q", "origin", "main"))
	first := w.out.Len()
	e2e.Must(t, "the first run under the fleet key runs", w.task())
	e2e.Check(t, "the run names the optional input that the repository lacks", func(context.Context) error {
		if want := "the repository lacks the input " + secretsMissing + ": it counts as empty"; !strings.Contains(w.out.String()[first:], want) {
			return fmt.Errorf("the run never says %q", want)
		}
		return nil
	})
	e2e.Check(t, "the DNS token opens by the fleet key", secretsOpens("ws-dns-token", dnsToken))
	e2e.Check(t, "Caddy runs with the new DNS token", func(context.Context) error {
		data, err := os.ReadFile("/run/credentials/caddy.service/ws-dns-token")
		if err != nil {
			return err
		}
		if string(data) != dnsToken {
			return errors.New("Caddy's credential is not the new DNS token")
		}
		return nil
	})
	e2e.Check(t, "Caddy keeps its certificate", ran(ws, "ubuntu", "host", "caddy", "certificate"))
	e2e.Check(t, "the App's key opens whole, with its newlines", secretsOpens("ws-github-app-private-key", w.seeded.key))
	e2e.Check(t, "git's tokens open", secretsOpens("ws-git-tokens", w.seeded.gitTokens))
	e2e.Check(t, "a shared value opens by the fleet key", secretsOpens("ws-review-claude-token", w.seeded.token))
	e2e.Check(t, "the reviewer App's key opens whole", secretsOpens("ws-github-review-app-private-key", w.seeded.reviewKey))
	e2e.Check(t, "the credentials are root's 600", secretsStats("%U %a", secretsCreds+"/ws-*", "root 600"))
	secretsSeals(t)
	// claude's metrics leave by the host's collector. The endpoint's line is compared, never
	// printed.
	e2e.Check(t, "the host's claude.env sets the endpoint", secretsLastLine("/etc/otelcol-contrib/claude.env",
		"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT="+w.endpoint))
	e2e.Check(t, "the host's claude.env is root's 600", printing("600 root root", "stat", "-c", "%a %U %G",
		"/etc/otelcol-contrib/claude.env"))
	// The bot's cases, on the file that this run wrote.
	w.notify(t)
	w.runs(t)
	w.outage(t)
	w.broken(t)
	w.gitProxy(t)
	w.gitProxyAdded(t)
	w.refusals(t)
	w.vpn(t)
}

// runs holds the cases of the runs after the first: a second, one without --secrets, and the
// timer's.
func (w *secretsWork) runs(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the run leaves nothing to do", w.task("--plan"))
	before, err := secretsSums()
	e2e.Fatal(t, err)
	e2e.Must(t, "the second run runs", w.task())
	e2e.Check(t, "the second run keeps the fleet key and the credentials", secretsKept(before))
	// Once the clone stands, a run without --secrets runs the task too, and removes no credential.
	e2e.Must(t, "a run without --secrets runs", func(ctx context.Context) error { return w.checked(ctx, secretsPlain...) })
	e2e.Check(t, "the run without --secrets keeps the fleet key and the credentials", secretsKept(before))
	e2e.Check(t, "a plan without --secrets leaves nothing to do", func(ctx context.Context) error {
		return w.checked(ctx, slices.Concat(secretsPlain, []string{"--plan"})...)
	})
	e2e.Check(t, "the timer is on", ran("systemctl", "is-enabled", "--quiet", "ws-secrets-fetch.timer"))
	// The timer's run, whose output the leak check at the end reads. It passes --cut-work, as a
	// changed secret waits for no work to end. The cases' other runs go without it, as a run by hand does.
	timer := secretsSetup("--cut-work")
	r := e2e.Cmd{Args: append([]string{"env", "WS_SECRETS_IF_MOVED=1"}, timer...), Bound: secretsBound}.Run(t.Context())
	w.out.WriteString(r.Stdout + r.Stderr)
	e2e.Fatal(t, r.Exits(0))
	// The unit itself starts, by the ws that the job installed, with the arguments of the run above.
	e2e.Check(t, "the timer's service runs setup in place", func(ctx context.Context) error {
		line, err := text(ctx, "systemctl", "show", "-P", "ExecStart", secretsUnit)
		if err != nil {
			return err
		}
		if want := "argv[]=" + strings.Join(timer, " ") + " ;"; !strings.Contains(line, want) {
			return fmt.Errorf("ExecStart %q holds no %q", line, want)
		}
		return nil
	})
	e2e.Must(t, "the timer's service starts", func(ctx context.Context) error {
		return e2e.Cmd{Args: []string{"systemctl", "start", secretsUnit}, Bound: 300 * time.Second}.Run(ctx).Exits(0)
	})
	log := e2e.Run(t.Context(), "journalctl", "-u", secretsUnit, "-o", "cat", "--no-pager")
	e2e.Fatal(t, secretsHidden(log))
	w.out.WriteString(log.Stdout)
	e2e.Check(t, "the service stops where nothing moved", func(context.Context) error {
		if !strings.Contains(log.Stdout, "nothing moved") {
			return fmt.Errorf("the journal of %s never says nothing moved", secretsUnit)
		}
		return nil
	})
	journalKept(t, "the journal keeps the fetch's tokens out", secretsUnit)
}

// broken holds the cases of a credential whose bytes changed: the run fails, names the reset and
// leaves it as the case left it.
func (w *secretsWork) broken(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	cred := filepath.Join(secretsCreds, "ws-github-app-private-key")
	sealed := filepath.Join(w.dir, "sealed")
	e2e.Fatal(t, e2e.Run(ctx, "cp", "-p", cred, sealed).Exits(0))
	e2e.Fatal(t, secretsFlip(cred))
	changed, err := secretsSum(cred)
	e2e.Fatal(t, err)
	e2e.Must(t, "a credential that does not open names the reset", func(ctx context.Context) error {
		return w.refusedRun(ctx, "a credential that does not open", "ubuntu/runbook.md#the-keys-reset")
	})
	e2e.Check(t, "it stays as the case left it", func(context.Context) error {
		sum, err := secretsSum(cred)
		if err != nil {
			return err
		}
		return e2e.Equal(sum, changed)
	})
	e2e.Fatal(t, e2e.Run(ctx, "cp", "-p", sealed, cred).Exits(0))
	e2e.Must(t, "a run after the first is back runs", w.task())
	e2e.Check(t, "the key opens after it", secretsOpens("ws-github-app-private-key", w.seeded.key))
}
