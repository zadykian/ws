package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The hooks of .githooks, run by git on a throwaway repository with the stand-in list: they build
// this program with .tools/run's Go, as at a commit.

// hooked returns a repository whose hooks are those of root's .githooks.
func hooked(t *testing.T, root string) *repo {
	t.Helper()
	r := newRepo(t)
	for _, name := range []string{"TMPDIR", "GOTMPDIR"} {
		if v, ok := os.LookupEnv(name); ok {
			r.env = append(r.env, name+"="+v)
		}
	}
	r.git("config", "core.hooksPath", filepath.Join(root, ".githooks"))
	r.commit("a.txt", "clean\n", "the base")
	return r
}

// try runs git in the repository and returns its output and error.
func (r *repo) try(args ...string) (string, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // the tests' own arguments
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// checkout is the root of the checkout that holds this package.
func checkout(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHooks(t *testing.T) {
	t.Parallel()
	r := hooked(t, checkout(t))
	for _, c := range []struct {
		name, text, message string
		all                 bool
		want                string
	}{
		{"a clean commit", "clean\nmore\n", "a clean one", false, ""},
		{"an added line", "clean\nan acmeword\n", "add", false, "a.txt:2"},
		{"a message", "clean\nother\n", "a subject\n\nfoo bar here", false, "line 3"},
		{"an added line, by commit -a", "clean\nFOO_BAR\n", "add", true, "a.txt:2"},
	} {
		if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		args := []string{"commit", "-q", "-m", c.message}
		if c.all {
			args = append(args, "-a")
		} else {
			r.git("add", "a.txt")
		}
		out, err := r.try(args...)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: refused: %v: %s", c.name, err, out)
		case c.want != "" && (err == nil || !strings.Contains(out, c.want)):
			t.Errorf("%s: got %v and %q, want a refusal that names %s", c.name, err, out, c.want)
		}
		noStandIn(t, c.name, out)
		r.git("reset", "-q", "--hard")
	}
}

// A hook refuses the commit where Go cannot be fetched or the check does not build, as the
// staged changes are unchecked then. Each hook stands alone in a checkout of its own.
func TestHooksRefuseWithoutTheCheck(t *testing.T) {
	t.Parallel()
	own := checkout(t)
	goRun := "#!/bin/sh\nexec " + filepath.Join(own, ".tools", "run") + " \"$@\"\n"
	for _, c := range []struct {
		name, run, words string
		pass             bool
	}{
		{"a check that passes", goRun, "package main\n\nfunc main() {}\n", true},
		{"no Go", "#!/bin/sh\nexit 1\n", "package main\n\nfunc main() {}\n", false},
		{"no build", goRun, "package main\n", false},
	} {
		for _, hook := range []string{"pre-commit", "commit-msg"} {
			root := fakeCheckout(t, own, hook, c.run, c.words)
			r := hooked(t, own)
			r.git("config", "core.hooksPath", filepath.Join(root, ".githooks"))
			r.write("a.txt", "clean\nfine\n")
			if out, err := r.try("commit", "-q", "-m", "a clean one"); (err == nil) != c.pass {
				t.Errorf("%s, %s: got %v and %q, want a pass %t", c.name, hook, err, out, c.pass)
			}
		}
	}
}

// fakeCheckout writes a checkout that holds own's hook alone, and the .tools/run and the
// program's main.go given, and returns its root.
func fakeCheckout(t *testing.T, own, hook, run, words string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(own, ".githooks", hook)) //nolint:gosec // the checkout's hook
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, text := range map[string]string{
		".githooks/" + hook: string(text), ".tools/run": run, ".tools/words/main.go": words,
		"go.mod": "module trial\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil { //nolint:gosec // a hook and run are programs
			t.Fatal(err)
		}
	}
	// The hook keeps Go's cache in the checkout's .cache: own's spares a build of the runtime.
	if err := os.Symlink(filepath.Join(own, ".cache"), filepath.Join(root, ".cache")); err != nil {
		t.Fatal(err)
	}
	return root
}
