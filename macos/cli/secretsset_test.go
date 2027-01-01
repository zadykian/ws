package cli

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// pemLines are the lines of a made-up key, longer than one read of the terminal.
var pemLines = append(append([]string{"-----BEGIN MADE-UP KEY-----"},
	slices.Repeat([]string{strings.Repeat("bWFk", 16)}, 25)...), "-----END MADE-UP KEY-----")

// paste is text as a terminal sends a paste once pasteOn is set, each newline as a carriage return.
func paste(text string) string {
	return pasteStart + strings.ReplaceAll(text, "\n", "\r") + pasteEnd
}

// setFixture is a Mac with the tools, whose tree declares the inputs A and B. The secrets repository
// is set up, and fnox changes its file.
func setFixture(terminal bool) (enginecli.Env, *secretstest.Mac) {
	m := effecttest.NewMachine()
	dir := secrets.Tree + "/ubuntu/roles"
	m.Dirs[dir], m.Dirs[dir+"/git"] = 0o755, 0o755
	m.Files[dir+"/git/"+secrets.InputsFile] = []byte("[bootstrap.secrets]\nA = \"A\"\nB = \"B\"\n")
	m.Files["/usr/local/bin/fnox"], m.Files[secrets.Plugin] = []byte("fnox"), []byte("plugin")
	m.Links["/usr/local/bin/age-plugin-tag"] = secrets.Plugin
	mac := secretstest.New(m, map[string]string{"fnox.toml": sharedText})
	m.Results["git -C "+mac.Dir+" status --porcelain=v1 -- fnox.toml"] = effecttest.Result{Out: []byte(" M fnox.toml\n")}
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = mac
	p.Console = &clitest.Console{Terminal: terminal, Output: terminal}
	return p, mac
}

func setWs(p enginecli.Env, stdin string, names ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, stdin, append([]string{"macos", "secrets", "set"}, names...)...)
}

// A paste of several lines is one value, with or without a newline at its end, and the next prompt
// takes what follows it. A key before the paste cuts nothing. Without the mark of a paste, each Enter
// ends a value.
func TestSecretsSetReadsEachValueAtAPrompt(t *testing.T) {
	t.Parallel()
	pem := strings.Join(pemLines, "\n")
	for name, c := range map[string]struct {
		typed string
		want  []string
	}{
		"typed":                       {"one\rtwo\r", []string{"one", "two"}},
		"a paste of a line":           {paste("one") + "\r" + paste("two") + "\r", []string{"one", "two"}},
		"a paste of a key":            {paste(pem) + "\rtwo\r", []string{pem, "two"}},
		"a paste that ends by a line": {paste(pem+"\n") + "\rtwo\r", []string{pem + "\n", "two"}},
		"a key at the second prompt":  {"one\r" + paste(pem) + "\r", []string{"one", pem}},
		"a letter before a paste":     {"v" + paste(pem) + "\rtwo\r", []string{"v" + pem, "two"}},
		"an Escape before a paste":    {"\x1b" + paste(pem) + "\rtwo\r", []string{pem, "two"}},
		"two pastes in a value":       {paste("one\n") + paste(pem) + "\rtwo\r", []string{"one\n" + pem, "two"}},
		"a paste with CRLF":           {pasteStart + "1\r\n\r\n2" + pasteEnd + "\rtwo\r", []string{"1\n\n2", "two"}},
	} {
		p, mac := setFixture(true)
		status, stdout, stderr := setWs(p, c.typed, "A", "B")
		if status != 0 || !slices.Equal(mac.Inputs, c.want) {
			t.Errorf("%s: status = %d, fnox read %q, want %q; stderr = %q", name, status, mac.Inputs, c.want, stderr)
		}
		if want := pasteOn + "A: \r\nB: \r\n" + pasteOff; !strings.Contains(stderr, want) {
			t.Errorf("%s: the prompts are %q, want %q", name, stderr, want)
		}
		if strings.Contains(stdout+stderr, "two") || strings.Contains(stdout+stderr, pemLines[1]) {
			t.Errorf("%s: a value shows: stdout = %q, stderr = %q", name, stdout, stderr)
		}
	}
}

func TestSecretsSetTakesTheWholeOfStandardInput(t *testing.T) {
	t.Parallel()
	pem := strings.Join(pemLines, "\n") + "\n"
	p, mac := setFixture(false)
	status, _, stderr := setWs(p, pem, "A")
	if status != 0 || !slices.Equal(mac.Inputs, []string{pem}) {
		t.Errorf("status = %d, fnox read %q, want the key whole; stderr = %q", status, mac.Inputs, stderr)
	}
	if strings.Contains(stderr, pasteOn) {
		t.Errorf("set asks without a terminal: %q", stderr)
	}
}

// Each refusal leaves the repository alone. In raw mode a Ctrl-C is a key, which drops the
// lines of a paste before it.
func TestSecretsSetRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		euid     int
		terminal bool
		stdin    string
		names    []string
		status   int
		want     string
	}{
		"root":                          {0, true, "one\r", []string{"A"}, 1, "run it as yourself, not root"},
		"no name":                       {501, true, "", nil, 2, "requires at least 1 arg"},
		"two names without a terminal":  {501, false, "one\n", []string{"A", "B"}, 1, "standard input gives one value: give one NAME"},
		"an empty standard input":       {501, false, "", []string{"A"}, 1, "the value of A is empty, so nothing is set"},
		"an Enter alone":                {501, true, "\r", []string{"A"}, 1, "the value of A is empty, so nothing is set"},
		"a Ctrl-C":                      {501, true, "one\r\x03", []string{"A", "B"}, 1, "no value of B, so nothing is set: a Ctrl-C"},
		"a Ctrl-C after a paste's line": {501, true, paste("one\n") + "\x03", []string{"A"}, 1, "no value of A, so nothing is set: a Ctrl-C"},
		"a key that never ends":         {501, true, "\x1b" + strings.Repeat("1", 300), []string{"A"}, 1, "no value of A, so nothing is set: short buffer"},
	} {
		p, mac := setFixture(c.terminal)
		p.Euid = c.euid
		status, _, stderr := setWs(p, c.stdin, c.names...)
		if status != c.status || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: status = %d, stderr = %q; want %d, %q", name, status, stderr, c.status, c.want)
		}
		if cloned(mac.Calls) || len(mac.Inputs) != 0 {
			t.Errorf("%s: set cloned the repository: %q", name, mac.Calls)
		}
		if strings.Count(stderr, pasteOn) != strings.Count(stderr, pasteOff) {
			t.Errorf("%s: set leaves the paste's mode on: %q", name, stderr)
		}
	}
}

// The prompts and the paste's mode go to stderr, so a paste is no one value where a file takes it.
func TestSecretsSetRefusesAPromptThatNoTerminalShows(t *testing.T) {
	t.Parallel()
	p, mac := setFixture(true)
	p.Console = &clitest.Console{Terminal: true}
	status, _, stderr := setWs(p, paste("one\ntwo")+"\r", "A")
	if status != 1 || !strings.Contains(stderr, "stderr is no terminal") || strings.Contains(stderr, pasteOn) {
		t.Errorf("status = %d, stderr = %q; want the refusal, before any prompt", status, stderr)
	}
	if cloned(mac.Calls) || len(mac.Inputs) != 0 {
		t.Errorf("set cloned the repository: %q", mac.Calls)
	}
}

// rawConsole closes raw once Raw runs, and counts each restore.
type rawConsole struct {
	clitest.Console
	raw      chan struct{}
	restored int
}

func (c *rawConsole) Raw() (func() error, error) {
	close(c.raw)
	return func() error { c.restored++; return nil }, nil
}

// A signal at a prompt ends set, which would otherwise leave the shell a raw terminal.
func TestSecretsSetRestoresTheTerminalOnASignal(t *testing.T) { //nolint:paralleltest // it sends the process a signal
	for _, sig := range stops {
		p, mac := setFixture(true)
		console := &rawConsole{Console: clitest.Console{Terminal: true, Output: true}, raw: make(chan struct{})}
		p.Console = console
		in, w := io.Pipe()
		var out, errs bytes.Buffer
		done := make(chan int, 1)
		go func() {
			done <- enginecli.Execute(context.Background(), enginecli.Root(p, Command(p)),
				[]string{"macos", "secrets", "set", "A"}, in, &out, &errs)
		}()
		<-console.raw
		if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		select {
		case status := <-done:
			if status != 1 || !strings.HasSuffix(errs.String(), "no value of A, so nothing is set: context canceled\n") {
				t.Errorf("set on %v: status = %d, stderr = %q", sig, status, errs.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("set on %v still waits for the value", sig)
		}
		_ = w.Close()
		if console.restored != 1 || !strings.Contains(errs.String(), pasteOff) || cloned(mac.Calls) {
			t.Errorf("set on %v restored the terminal %d times, said %q and ran %q", sig, console.restored, errs.String(), mac.Calls)
		}
	}
}

func TestSecretsSetRemovesTheCloneOnASignal(t *testing.T) { //nolint:paralleltest // it sends the process a signal
	for _, sig := range stops {
		p, mac := setFixture(false)
		mac.Results[checksLine] = effecttest.Result{Out: []byte(pending)}
		p.Machine = &signaled{Mac: mac, sig: sig, at: checksLine}
		status, _, stderr := setWs(p, "one", "A")
		if status != 1 || !strings.Contains(stderr, "stopped waiting for the checks") {
			t.Errorf("set on %v: status = %d, stderr = %q", sig, status, stderr)
		}
		if calls := mac.Calls; calls[len(calls)-1] != "run rm -rf "+mac.Base {
			t.Errorf("set on %v leaves the clone: %q", sig, calls)
		}
	}
}
