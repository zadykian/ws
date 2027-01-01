package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// secretsMissing is the optional input that fnox.toml lacks in each case.
const secretsMissing = "WS_TAILSCALE_AUTHKEY" //nolint:gosec // an input's name, no credential

// secretsSeed points the task at a new bare repository. It seeds fnox.toml
// with values, and with an empty declaration of each other input of the task's but secretsMissing.
func secretsSeed(t *testing.T) *secretsWork {
	t.Helper()
	ctx := t.Context()
	if _, err := os.Stat(secretsLocal); !errors.Is(err, os.ErrNotExist) {
		e2e.Fatal(t, fmt.Errorf("%s stands before the cases", secretsLocal))
	}
	w := &secretsWork{dir: t.TempDir()}
	w.seed = filepath.Join(w.dir, "seed")
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = os.Remove(secretsLocal)
		_ = e2e.Run(ctx, inMain("rm", "-f", secretsInMain)...).Exits(0)
	})
	local := fmt.Sprintf("[env]\nWS_SECRETS_REPO = %q\n", filepath.Join(w.dir, "secrets.git"))
	e2e.Fatal(t, os.WriteFile(secretsLocal, []byte(local), 0o644)) //nolint:gosec // mise reads it, as the tree's own files
	e2e.Fatal(t, e2e.Run(ctx, "mise", "trust", secretsLocal).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "incus", "file", "push", "--mode", "0700", *secretsGuest, "main"+secretsInMain).Exits(0))

	var err error
	w.host, err = os.Hostname()
	e2e.Fatal(t, err)
	// The fleet key is the one recipient here, so each value that the host gets opened by it.
	identity := filepath.Join(w.dir, "fleet")
	e2e.Fatal(t, e2e.Run(ctx, *secretsKeygen, "-o", identity).Exits(0))
	data, err := os.ReadFile(identity) //nolint:gosec // the test's own file
	e2e.Fatal(t, err)
	var fleet string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "AGE-SECRET-KEY-") {
			fleet = strings.TrimSuffix(line, "\n")
		}
	}
	if fleet == "" {
		e2e.Fatal(t, errors.New("age-keygen wrote no identity"))
	}
	e2e.Mask(fleet)
	fleetRecipient, err := text(ctx, *secretsKeygen, "-y", identity)
	e2e.Fatal(t, err)
	w.fnox, err = text(ctx, "mise", "-C", "/opt/ws/ubuntu/host", "which", "fnox")
	e2e.Fatal(t, err)
	e2e.Fatal(t, os.Mkdir(filepath.Join(w.dir, "fnox"), 0o700))
	e2e.Fatal(t, e2e.Run(ctx, "git", "init", "-q", "--bare", "-b", "main", filepath.Join(w.dir, "secrets.git")).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "git", "init", "-q", "-b", "main", w.seed).Exits(0))
	e2e.Fatal(t, w.git(ctx, "remote", "add", "origin", filepath.Join(w.dir, "secrets.git")))
	e2e.Fatal(t, w.write("fnox.toml", fmt.Sprintf("root = true\nif_missing = \"error\"\n\n[providers.age]\ntype = \"age\"\n\n"+
		"[providers.age.recipients]\nfleet = %q\n", fleetRecipient)))
	other := secretsHex(16)
	e2e.Mask(other)
	gitTokens := fmt.Sprintf("[\"https://git.ws.invalid\"]\ntoken = %q", other)
	// The App's key, as GitHub issues one: PKCS#1, so its value holds newlines, which each step
	// keeps. Each line of its body is masked, as Actions masks a line at a time.
	key, body, err := secretsKey()
	e2e.Fatal(t, err)
	w.start = time.Now()
	w.values = append(append([]string{other}, body...), fleet)
	e2e.Fatal(t, w.fx(ctx, key, "set", "WS_GITHUB_APP_PRIVATE_KEY", "--provider", "age"))
	e2e.Fatal(t, w.fx(ctx, gitTokens, "set", "WS_GIT_TOKENS", "--provider", "age"))
	// otelcol's check takes the endpoint as a remote. claude.env holds it, so no leak case of the
	// host's files reads it.
	w.endpoint = "https://ci-" + secretsHex(8) + ".invalid:4317"
	e2e.Mask(w.endpoint)
	e2e.Fatal(t, w.fx(ctx, w.endpoint, "set", "OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "--provider", "age"))
	// The bot's token, of BotFather's form and made up, and a chat. notify.env holds the token on
	// the host, as claude.env holds the endpoint.
	w.bot = fmt.Sprintf("%d:ci%s", 100000000+secretsBelow(900000000), secretsHex(16))
	e2e.Mask(w.bot)
	w.chat = fmt.Sprintf("-100%d", 1000000000+secretsBelow(1000000000))
	e2e.Fatal(t, w.fx(ctx, w.bot, "set", "WS_TELEGRAM_TOKEN", "--provider", "age"))
	e2e.Fatal(t, w.fx(ctx, w.chat, "set", "WS_TELEGRAM_CHAT", "--provider", "age"))
	e2e.Fatal(t, w.declare(ctx))
	token := secretsHex(16)
	e2e.Mask(token)
	w.values = append(w.values, token)
	e2e.Fatal(t, w.fx(ctx, token, "set", "WS_REVIEW_CLAUDE_TOKEN", "--provider", "age"))
	// The reviewer App's key, made up as the author's, which the git proxy loads for review's calls.
	reviewKey, reviewBody, err := secretsKey()
	e2e.Fatal(t, err)
	w.values = append(w.values, reviewBody...)
	e2e.Fatal(t, w.fx(ctx, reviewKey, "set", "WS_GITHUB_REVIEW_APP_PRIVATE_KEY", "--provider", "age"))
	e2e.Fatal(t, w.publish(ctx, "ci: seed the host's secrets"))
	w.seeded = secretsSeeded{fleet: fleet, key: key, gitTokens: gitTokens, token: token, reviewKey: reviewKey}
	return w
}

// write writes a file of the clone.
func (w *secretsWork) write(name, text string) error {
	return os.WriteFile(filepath.Join(w.seed, name), []byte(text), 0o600) //nolint:gosec // a file of the clone, by a name of the test's
}

// declare declares each input of the task's that fnox.toml lacks, empty, as the Mac's init does. It
// leaves secretsMissing out, as a release that adds an input does until init runs.
func (w *secretsWork) declare(ctx context.Context) error {
	r := e2e.Run(ctx, "mise", "-C", "/opt/ws/ubuntu/host", "-E", "ws,secrets", "bootstrap", "secrets", "status", "--json")
	if err := r.Exits(0); err != nil {
		return err
	}
	var inputs []struct {
		Env string `json:"env"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &inputs); err != nil {
		return fmt.Errorf("the task's status: %w", err)
	}
	for _, input := range inputs {
		if input.Env == secretsMissing {
			continue
		}
		data, err := os.ReadFile(filepath.Join(w.seed, "fnox.toml"))
		if err != nil {
			return err
		}
		if regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(input.Env) + ` *=`).Match(data) {
			continue
		}
		if err := w.fx(ctx, "", "set", input.Env, "--provider", "age"); err != nil {
			return err
		}
	}
	return nil
}

// drop takes the line of an input out of fnox.toml, as a merge that loses it does.
func (w *secretsWork) drop(name string) error {
	data, err := os.ReadFile(filepath.Join(w.seed, "fnox.toml"))
	if err != nil {
		return err
	}
	line := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + ` *=.*\n?`)
	if n := len(line.FindAll(data, -1)); n != 1 {
		return fmt.Errorf("fnox.toml holds %d lines of %s, want 1", n, name)
	}
	return w.write("fnox.toml", string(line.ReplaceAll(data, nil)))
}

// secretsSeeded holds the values that the cases open from their credentials.
type secretsSeeded struct {
	fleet, key, gitTokens, token, reviewKey string
}
