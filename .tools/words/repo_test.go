package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo is a throwaway git repository, whose git runs with an environment of its own. Its home
// holds the stand-in list where the hooks read the local list.
type repo struct {
	t   *testing.T
	dir string
	env []string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	dir, home := t.TempDir(), t.TempDir()
	list := filepath.Join(home, ".config", "ws", "forbidden-words")
	if err := os.MkdirAll(filepath.Dir(list), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte(standIn), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, dir: dir, env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "LC_ALL=C",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}}
	r.git("init", "-q", "-b", "main")
	r.git("config", "commit.gpgsign", "false")
	return r
}

// git runs git in the repository and returns its output, trimmed.
func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // the tests' own arguments
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write writes text to the file name of the repository and stages it.
func (r *repo) write(name, text string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "--", name)
}

// commit commits name holding text, with message.
func (r *repo) commit(name, text, message string) {
	r.t.Helper()
	r.write(name, text)
	r.git("commit", "-q", "-m", message)
}

// checker returns a checker of the stand-in words on the repository, and its output.
func (r *repo) checker() (checker, *bytes.Buffer) {
	r.t.Helper()
	var out bytes.Buffer
	return checker{words: standInWords(r.t), dir: r.dir, env: r.env, out: &out}, &out
}

// noStandIn fails where out holds a stand-in word, as the output must never say what matched.
func noStandIn(t *testing.T, name, out string) {
	t.Helper()
	for _, w := range []string{"acmeword", "foo", "bar", "baz", "qux", "toile"} {
		if strings.Contains(strings.ToLower(out), w) {
			t.Errorf("%s: the output holds a stand-in word: %q", name, out)
		}
	}
}
