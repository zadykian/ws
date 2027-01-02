package cli

import (
	"bytes"
	"io"
	"maps"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/ikeward"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// The task gives the first line to fnox's --only whole, and sets each name of the second as empty, so
// standard output holds the names alone.
func TestSecretsInputsPrintsTheNamesItHoldsAndLacks(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/clone/fnox.toml"] = []byte("root = true\n[providers.age]\ntype = \"age\"\nrecipients.nano = \"age1nano\"\n[secrets]\n" +
		"WS_TELEGRAM_CHAT = { provider = \"age\", value = \"c2VhbGVk\" }\nWS_DNS_TOKEN = { provider = \"age\", value = \"\" }\n" +
		"PATH = { provider = \"age\", value = \"c2VhbGVk\" }\n")
	p := clitest.Env()
	p.Machine = m
	c := newSecretsCmd(p)
	var out, errOut bytes.Buffer
	c.SetArgs([]string{"inputs", "/clone"})
	c.SetOut(&out)
	c.SetErr(&errOut)
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	want := "WS_DNS_TOKEN,WS_TELEGRAM_CHAT\n" +
		"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT,WS_GITHUB_APP_PRIVATE_KEY,WS_GITHUB_REVIEW_APP_PRIVATE_KEY,WS_GIT_TOKENS," +
		"WS_REVIEW_CLAUDE_TOKEN,WS_TAILSCALE_AUTHKEY,WS_TELEGRAM_TOKEN,WS_VPN_DNS,WS_VPN_DOMAINS,WS_VPN_FLOORS," +
		"WS_VPN_PASSWORD,WS_VPN_SSWAN\n"
	if out.String() != want {
		t.Errorf("inputs prints %q, want %q", out.String(), want)
	}
	if want := "fnox.toml: \"PATH\" is no input of this ws, so no command gets it\n"; errOut.String() != want {
		t.Errorf("inputs says %q, want %q", errOut.String(), want)
	}
}

// A refusal reaches the task as an exit alone, so the command prints no list beside it.
func TestSecretsInputsFailsOnARefusedFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/clone/fnox.toml"] = []byte("root = true\n[leases.x]\n")
	p := clitest.Env()
	p.Machine = m
	c := newSecretsCmd(p)
	var out bytes.Buffer
	c.SetArgs([]string{"inputs", "/clone"})
	c.SetOut(&out)
	c.SetErr(io.Discard)
	c.SilenceUsage = true
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), `the key "leases"`) || out.Len() != 0 {
		t.Errorf("inputs of a file with a lease = %v, printing %q; want a refusal alone", err, out.String())
	}
}

// runEmpty lists the empty inputs in a run of the secrets task, on a host whose values are yml. Each
// input holds "filled", but those of env.
func runEmpty(yml string, env map[string]string) (int, string, string) {
	run := map[string]string{"MISE_TASK_NAME": secretsTask}
	for _, name := range secretInputs {
		run[name] = "filled"
	}
	maps.Copy(run, env)
	p := clitest.WithEnv(fakeProcess(), run)
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(yml)
	p.Machine, p.Euid = m, 0
	return runWs(p, "", "ubuntu", "host", "secrets", "empty")
}

// The host's own WS_VPN_ENABLED decides whether the VPN's inputs count, as one host of the fleet
// runs it.
func TestSecretsEmptyNamesTheEmptyInputs(t *testing.T) {
	t.Parallel()
	noVPN := map[string]string{ikeward.SswanVar: "", ikeward.DNSVar: ""}
	for _, c := range []struct {
		name, yml string
		env       map[string]string
		want      string
	}{
		{"no input empty", "---\n", nil, ""},
		{"an empty key and a blank token", "---\n", map[string]string{tailnet.AuthKeyVar: "", notify.TokenVar: " \n"},
			tailnet.AuthKeyVar + "\n" + notify.TokenVar + "\n"},
		{"no VPN's value on a host without the VPN", "---\n", noVPN, ""},
		{"no VPN's value on the host of the VPN", "---\n" + vpnOn, noVPN, ikeward.SswanVar + "\n" + ikeward.DNSVar + "\n"},
	} {
		status, stdout, stderr := runEmpty(c.yml, c.env)
		if status != 0 || stdout != c.want {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q; want 0 and %q", c.name, status, stdout, stderr, c.want)
		}
	}
}

// Outside the task no input is set, and an empty list there would say that each has a value.
func TestSecretsEmptyFailsOutsideTheTask(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := runEmpty("---\n", map[string]string{"MISE_TASK_NAME": "other"})
	if status != 1 || stdout != "" || !strings.Contains(stderr, "the host's secrets task alone runs this command") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1, no name and the task", status, stdout, stderr)
	}
}
