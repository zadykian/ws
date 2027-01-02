package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

const (
	appKey  = "WS_GITHUB_APP_PRIVATE_KEY"
	gitToks = "WS_GIT_TOKENS"
	// pem is a value of several lines, made up for the tests.
	pem = "-----BEGIN MADE-UP KEY-----\nbWFkZQ==\n-----END MADE-UP KEY-----\n"
	tok = "made-up-token"
	// fnoxRemove is fnox remove of an input in the clone.
	fnoxRemove = "env -u FNOX_AGE_KEY -u FNOX_PROFILE PATH=/usr/local/bin:/usr/bin SSH_AUTH_SOCK= FNOX_AGE_KEY_FILE=" +
		keyFile + ` sh -c cd "$1" && shift && exec "$@" sh ` + cloneDir + " fnox remove "
)

// setMac is a Mac whose tree declares the two inputs, and whose clone holds fnoxWrote, where
// WS_GIT_TOKENS is missing. fnox changes the file.
func setMac() *secretstest.Mac {
	m := effecttest.NewMachine()
	m.Dirs[roles], m.Dirs[roles+"/git"] = 0o755, 0o755
	m.Files[roles+"/git/"+secrets.InputsFile] = []byte("[bootstrap.secrets]\n" +
		appKey + " = \"" + appKey + "\"\n" + gitToks + " = { env = \"" + gitToks + "\" }\n")
	m.Files["/usr/local/bin/fnox"], m.Files[secrets.Plugin] = []byte("fnox"), []byte("plugin")
	m.Links["/usr/local/bin/age-plugin-tag"] = secrets.Plugin
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte(cloneBase + "\n")}
	m.Results[statusLine] = effecttest.Result{Out: []byte(" M fnox.toml\n")}
	return secretstest.New(m, map[string]string{"fnox.toml": fnoxWrote})
}

// setOn is set on m, whose prompts are answered by values in turn. given keeps each answer, which
// the run clears.
func setOn(m *secretstest.Mac, values ...string) (s secrets.Set, out *strings.Builder, given *[][]byte) {
	out, given = &strings.Builder{}, &[][]byte{}
	k := &clock{now: time.Date(2026, 11, 19, 18, 0, 0, 0, time.UTC)}
	env := map[string]string{"HOME": "/h", "PATH": "/usr/bin"}
	return secrets.Set{
		M: m, Getenv: func(name string) string { return env[name] }, Out: out, Sleep: k.Sleep, Now: k.Now,
		Ask: func(_ context.Context, names []string, take func([]byte) error) error {
			if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run ") }) {
				return fmt.Errorf("set ran %q before it asked", m.Calls)
			}
			for i := range names {
				value := []byte(values[i])
				*given = append(*given, value)
				if err := take(value); err != nil {
					return err
				}
			}
			return nil
		},
	}, out, given
}

// An input that the file holds is removed first, as fnox set would keep its default. One that it
// lacks is set alone, as fnox remove fails at it.
func TestSetSetsEachInputByOneChange(t *testing.T) {
	t.Parallel()
	m := setMac()
	s, out, given := setOn(m, pem, tok)
	if err := s.Run(t.Context(), []string{appKey, gitToks}); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"remove", appKey}, {"set", appKey, "--provider", "age"}, {"set", gitToks, "--provider", "age"}}
	if got := m.Fnoxed(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("set ran fnox %q, want %q", got, want)
	}
	if got, want := m.Inputs, []string{"", pem, tok}; !slices.Equal(got, want) {
		t.Errorf("fnox read %q, want %q", got, want)
	}
	landed := m.Landed()
	wantLanding := secrets.Landing{Topic: "set", Title: "chore: set 2 inputs",
		Body: "A new value of each: " + appKey + ", " + gitToks + "."}
	if len(landed) != 1 || landed[0].Landing != wantLanding || !slices.Equal(landed[0].Files, []string{"fnox.toml"}) {
		t.Errorf("set landed %+v, want %+v of fnox.toml once", landed, wantLanding)
	}
	if !strings.HasSuffix(out.String(), "merged "+secretstest.Pull+"\neach host takes the change at its next hourly "+
		"fetch, or at once by ws macos servers enroll NAME\n") {
		t.Errorf("set ends by %q, want the merge, then when a host takes the change", out)
	}
	if m.Calls[len(m.Calls)-1] != "run rm -rf "+cloneBase {
		t.Errorf("the clone stays: %q", m.Calls)
	}
	for _, value := range *given {
		if !bytes.Equal(value, make([]byte, len(value))) {
			t.Error("a value stays in memory after the run")
		}
	}
}

// A value is in fnox's standard input alone, also where the run fails.
func TestSetWritesAValueNowhereElse(t *testing.T) {
	t.Parallel()
	refused := effecttest.Result{Err: errors.New("refused")}
	for name, c := range map[string]struct {
		line string
		got  effecttest.Result
	}{
		"a full run":   {statusLine, effecttest.Result{Out: []byte(" M fnox.toml\n")}},
		"fnox fails":   {fnoxSet + appKey + " --provider age", refused},
		"fnox removes": {fnoxRemove + appKey, refused},
		"merge fails":  {secrets.GH + " pr merge " + secretstest.Pull + " --merge --delete-branch --match-head-commit " + secretstest.Head, refused},
	} {
		m := setMac()
		m.Results[c.line] = c.got
		s, out, _ := setOn(m, tok)
		err := s.Run(t.Context(), []string{appKey})
		if (err == nil) != (c.got.Err == nil) {
			t.Errorf("%s: set gives %v", name, err)
		}
		if strings.Contains(out.String()+errString(err)+strings.Join(m.Calls, "\n"), tok) {
			t.Errorf("%s: the value is in an argument, the error or what set says", name)
		}
		for file, data := range m.Machine.Files {
			if bytes.Contains(data, []byte(tok)) {
				t.Errorf("%s: %s holds the value", name, file)
			}
		}
	}
}

// Each refusal comes before a prompt, and before a clone.
func TestSetRefusesBeforeItAsks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		names []string
		lacks string
		want  string
	}{
		"a misspelt name": {[]string{gitToks, "WS_GIT_TOKEN"}, "",
			"no role declares the input WS_GIT_TOKEN: give one of " + appKey + ", " + gitToks},
		"a name given twice": {[]string{gitToks, appKey, gitToks}, "", "the input WS_GIT_TOKENS is given twice: give it once"},
		"no fnox":            {[]string{gitToks}, "/usr/local/bin/fnox", "no /usr/local/bin/fnox: run ws macos setup first"},
		"no plugin":          {[]string{gitToks}, secrets.Plugin, "no " + secrets.Plugin + ": run ws macos setup first"},
	} {
		m := setMac()
		delete(m.Machine.Files, c.lacks)
		s, _, _ := setOn(m)
		s.Ask = func(context.Context, []string, func([]byte) error) error {
			t.Errorf("%s: set asked for a value", name)
			return errors.New("asked")
		}
		if err := s.Run(t.Context(), c.names); err == nil || err.Error() != c.want {
			t.Errorf("%s: set gives %v, want %q", name, err, c.want)
		}
		if count(m.Calls, "run ") != 0 {
			t.Errorf("%s: set ran %q", name, m.Calls)
		}
	}
}

// fnox stores newlines alone as an empty value. The prompts after an empty one are not asked.
func TestSetRefusesAnEmptyValueBeforeTheClone(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "\n", "\r\n\n"} {
		m := setMac()
		s, _, given := setOn(m, value, tok)
		err := s.Run(t.Context(), []string{appKey, gitToks})
		if err == nil || !strings.HasPrefix(err.Error(), "the value of "+appKey+" is empty, so nothing is set") {
			t.Errorf("set of %q gives %v, want it refused as empty", value, err)
		}
		if len(*given) != 1 || count(m.Calls, "run ") != 0 {
			t.Errorf("set of %q asked %d times and ran %q, want one prompt and no command", value, len(*given), m.Calls)
		}
	}
}

// Without the three recipients, no host or no card would open the value.
func TestSetRefusesARepositoryThatInitDidNotSetUp(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, want string }{
		"no fnox.toml":       {"", "the secrets repository is not set up: run ws macos secrets init"},
		"no recipient nano":  {strings.Replace(fnoxWrote, "nano = ", "other = ", 1), "the secrets repository is not set up: run ws macos secrets init"},
		"no recipient fleet": {strings.Replace(fnoxWrote, "fleet = ", "other = ", 1), "fnox.toml has no recipient fleet: run ws macos secrets init first"},
	} {
		m := setMac()
		if m.Machine.Files[sharedFile] = []byte(c.text); c.text == "" {
			delete(m.Machine.Files, sharedFile)
		}
		s, _, _ := setOn(m, tok)
		if err := s.Run(t.Context(), []string{gitToks}); err == nil || err.Error() != c.want {
			t.Errorf("%s: set gives %v, want %q", name, err, c.want)
		}
		if len(m.Fnoxed()) != 0 || m.Calls[len(m.Calls)-1] != "run rm -rf "+cloneBase {
			t.Errorf("%s: set ran fnox, or leaves the clone: %q", name, m.Calls)
		}
	}
}

// A failed check leaves the pull request open, as Land does for each change.
func TestSetLeavesThePullRequestOpenWhereACheckFails(t *testing.T) {
	t.Parallel()
	m := setMac()
	m.Results[secrets.GH+" pr checks "+secretstest.Pull+" --json name,bucket"] =
		effecttest.Result{Out: []byte(`[{"name":"values","bucket":"fail"}]`)}
	s, out, _ := setOn(m, tok)
	err := s.Run(t.Context(), []string{gitToks})
	if want := "the check values failed: " + secretstest.Pull; err == nil || err.Error() != want {
		t.Errorf("set past a failed check gives %v, want %q", err, want)
	}
	if count(m.Calls, "run "+secrets.GH+" pr merge") != 0 || count(m.Calls, "run "+secrets.GH+" pr close") != 0 {
		t.Errorf("set merged or closed the pull request: %q", m.Calls)
	}
	if strings.Contains(out.String(), "each host takes") || m.Calls[len(m.Calls)-1] != "run rm -rf "+cloneBase {
		t.Errorf("set says %q, or leaves the clone: %q", out, m.Calls)
	}
}

func TestSetFailsWhereFnoxLeavesFnoxTomlAsItWas(t *testing.T) {
	t.Parallel()
	m := setMac()
	m.Results[statusLine] = effecttest.Result{}
	s, _, _ := setOn(m, tok)
	err := s.Run(t.Context(), []string{gitToks})
	if want := "fnox set left fnox.toml of o/n unchanged, so nothing landed"; err == nil || err.Error() != want {
		t.Errorf("set that changes no file gives %v, want %q", err, want)
	}
	if len(m.Landed()) != 0 {
		t.Errorf("set landed %+v, want nothing", m.Landed())
	}
}

// fnox set adds to a file whose values are encrypted to its recipients.
func TestChangeSetEncryptsTheStaleValuesFirst(t *testing.T) {
	t.Parallel()
	m := setMac()
	c, err := secrets.OpenChange(t.Context(), m, func(string) string { return "" }, keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewFleet(&sealAge{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(t.Context(), gitToks, []byte(tok)); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"reencrypt", "-p", "age", "-f"}, {"set", gitToks, "--provider", "age"}}
	if got := m.Fnoxed(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("the change ran fnox %q, want %q", got, want)
	}
}
