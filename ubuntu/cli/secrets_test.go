package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The task gives the lines to fnox's --only as they are, so standard output holds the names alone.
func TestSecretsInputsPrintsALineForEachOnly(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/clone/fnox.toml"] = []byte("root = true\n[providers.age]\ntype = \"age\"\nrecipients.nano = \"age1nano\"\n[secrets]\n" +
		"WS_TELEGRAM_CHAT = { provider = \"age\", value = \"c2VhbGVk\" }\nWS_DNS_TOKEN = { provider = \"age\", value = \"\" }\n" +
		"PATH = { provider = \"age\", value = \"c2VhbGVk\" }\n")
	m.Files["/clone/fnox.ws-a.toml"] = []byte("[secrets]\nWS_GIT_TOKENS = { default = \"${WS_DNS_TOKEN}\" }\n")
	p := clitest.Env()
	p.Machine = m
	c := newSecretsCmd(p)
	var out, errOut bytes.Buffer
	c.SetArgs([]string{"inputs", "/clone", "ws-a"})
	c.SetOut(&out)
	c.SetErr(&errOut)
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	if want := "WS_DNS_TOKEN,WS_TELEGRAM_CHAT\nWS_DNS_TOKEN,WS_GIT_TOKENS,WS_TELEGRAM_CHAT\n"; out.String() != want {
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
	c.SetArgs([]string{"inputs", "/clone", "ws-a"})
	c.SetOut(&out)
	c.SetErr(io.Discard)
	c.SilenceUsage = true
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), `the key "leases"`) || out.Len() != 0 {
		t.Errorf("inputs of a file with a lease = %v, printing %q; want a refusal alone", err, out.String())
	}
}
