package notify_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/notify"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// The tokens and chats of these tests are made up.
const (
	token = "123456:made-up_TOKEN"
	chat  = "-1001234567890"
)

// envCheck is file/notify-env's check, {} standing for the new file.
func envCheck(t *testing.T) []string {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		File map[string]struct {
			Check []string `toml:"check"`
		} `toml:"file"`
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	return spec.File["notify-env"].Check
}

// hostEnv is a host with /etc/ws, the file holding text unless text is empty, and the env that gives
// the units the host's values of data.
func hostEnv(t *testing.T, text, data string) (*effecttest.Machine, kind.Env) {
	v, err := values.ParseHost([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o755, 0o755
	if text != "" {
		m.Files[notify.EnvFile] = []byte(text)
	}
	check := slices.Clone(envCheck(t))
	check[len(check)-1] = notify.EnvFile + ".ws-check"
	m.Results[strings.Join(check, " ")] = effecttest.Result{}
	return m, kind.Env{Data: v, Side: "host"}
}

// secretsRun is e in the secrets task's run, whose env sets each input of in.
func secretsRun(e kind.Env, in map[string]string) kind.Env {
	e.Hidden = []string{notify.TokenVar, notify.ChatVar}
	e.LookupEnv = func(k string) (string, bool) {
		v, ok := in[k]
		return v, ok
	}
	return e
}

// envUnit loads the role's units by e on m, and returns the file's.
func envUnit(t *testing.T, m *effecttest.Machine, e kind.Env) kind.Unit {
	us := rolestest.UnitsOn(t, m, e, rolestest.Specs(t, "notify/units.toml.tmpl", "notify/files/notify.env.tmpl",
		"notify/files/ws-notify@.service", "notify/files/on-failure.conf"))
	return rolestest.Unit(t, us, "file/notify-env")
}

func lines(token, chat, api string) string {
	return "WS_TELEGRAM_TOKEN=" + token + "\nWS_TELEGRAM_CHAT=" + chat + "\nWS_NOTIFY_API=" + api + "\n"
}

// The secrets task's plan shows the change that its run makes, never the token. An empty token
// removes the file, and a run without the task plans nothing.
func TestAPlanTakesTheRunsInputs(t *testing.T) {
	t.Parallel()
	old := "# header\n" + lines(token, chat, "https://api.telegram.org")
	for _, c := range []struct {
		name, file string
		in         map[string]string
		want       []string
	}{
		{"new inputs", "", map[string]string{notify.TokenVar: "999:other", notify.ChatVar: "42"}, []string{"create " + notify.EnvFile + " (content not shown)"}},
		{"a new token", old, map[string]string{notify.TokenVar: "999:other", notify.ChatVar: chat}, []string{"write " + notify.EnvFile + " (content not shown)"}},
		{"an empty token", old, map[string]string{notify.TokenVar: "", notify.ChatVar: chat}, []string{"remove " + notify.EnvFile}},
		{"an empty token and no file", "", map[string]string{notify.TokenVar: "", notify.ChatVar: ""}, nil},
		{"a run without the task", old, nil, nil},
	} {
		m, e := hostEnv(t, "", "")
		u := envUnit(t, m, e)
		if c.file != "" {
			if _, err := step.Run(t.Context(), []step.Step{envUnit(t, m, secretsRun(e, map[string]string{notify.TokenVar: token, notify.ChatVar: chat})).Step}, &effecttest.Out{}, false); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		if c.in != nil {
			u = envUnit(t, m, secretsRun(e, c.in))
		}
		got := rolestest.Changes(t, u)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: plan = %q, want %q", c.name, got, c.want)
		}
		for _, line := range got {
			if strings.Contains(line, "other") || strings.Contains(line, token) {
				t.Errorf("%s: the plan shows the token in %q", c.name, line)
			}
		}
		if c.file != "" && !strings.Contains(string(m.Files[notify.EnvFile]), token) {
			t.Errorf("%s: a plan changed the file", c.name)
		}
	}
}

// A run without the task keeps the file's token and chat, and takes the API's base from the values.
// The file is root's alone.
func TestARunKeepsTheFilesInputs(t *testing.T) {
	t.Parallel()
	m, e := hostEnv(t, "# by an older run\n"+lines(token, chat, "https://api.telegram.org"), "WS_NOTIFY_API: http://127.0.0.1:18080\n")
	if _, err := step.Run(t.Context(), []step.Step{envUnit(t, m, e).Step}, &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	got := string(m.Files[notify.EnvFile])
	if !strings.HasPrefix(got, "# Written by github.com/zadykian/ws,") || !strings.HasSuffix(got, "\n"+lines(token, chat, "http://127.0.0.1:18080")) {
		t.Errorf("notify.env = %q, want the header, the token, the chat and the fake's base", got)
	}
	if m.Modes[notify.EnvFile] != 0o600 {
		t.Errorf("notify.env's mode = %o, want 0600", m.Modes[notify.EnvFile])
	}
	if p := rolestest.Plan(t, envUnit(t, m, e)); len(p.Changes) != 0 {
		t.Errorf("a second plan = %q, want none", rolestest.Changes(t, envUnit(t, m, e)))
	}
}

// The check takes a token of BotFather's form and a numeric chat, and refuses a file that lacks
// either.
func TestTheCheckWantsATokenAndAChat(t *testing.T) {
	t.Parallel()
	check := envCheck(t)
	dir := t.TempDir()
	for _, c := range []struct {
		text string
		ok   bool
	}{
		{lines(token, chat, "https://api.telegram.org"), true},
		{lines(token, "42", "https://api.telegram.org"), true},
		{lines(token, "", "https://api.telegram.org"), false},
		{lines(token, "@channel", "https://api.telegram.org"), false},
		{lines("made-up", chat, "https://api.telegram.org"), false},
		{lines("123456:a b", chat, "https://api.telegram.org"), false},
		{"WS_TELEGRAM_CHAT=" + chat + "\n", false},
	} {
		path := filepath.Join(dir, "notify.env")
		if err := os.WriteFile(path, []byte("# header\n"+c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		args := slices.Clone(check[1:])
		args[len(args)-1] = path
		if err := exec.Command(check[0], args...).Run(); (err == nil) != c.ok { //nolint:gosec // the role's own check, on a file of the test
			t.Errorf("check of %q = %v, want ok %v", c.text, err, c.ok)
		}
	}
}
