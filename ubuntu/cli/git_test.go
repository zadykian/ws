package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// gitAnswers sets what git config answers of a text on stdin: its include paths and its names.
func gitAnswers(m *effecttest.Machine, paths, names string) {
	m.Results["git config --file - --type path --get-all include.path"] = effecttest.Result{Out: []byte(paths)}
	m.Results["git config --file - --name-only --list"] = effecttest.Result{Out: []byte(names)}
}

func TestGitIncludedExits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		paths, names string
		status       int
		stderr       string
	}{
		{"/etc/ws/gitconfig\n", "include.path\nuser.name\n", 0, ""},
		{"", "user.name\n", 1, ""},
		{"/etc/ws/gitconfig\n", "user.name\ninclude.path\n", 2,
			"ws ubuntu guest git included: ~/.gitconfig includes /etc/ws/gitconfig below its own settings, " +
				"which it then overrides: move the include to the top\n"},
	} {
		p, m := valuesProcess("")
		gitAnswers(m, c.paths, c.names)
		status, stdout, stderr := runWs(p, "[x]\n", "ubuntu", "guest", "git", "included")
		if status != c.status || stdout != "" || stderr != c.stderr {
			t.Errorf("names %q: status = %d, stdout %q, stderr %q; want %d and %q", c.names, status, stdout, stderr, c.status, c.stderr)
		}
	}
}

func TestGitCheckPassesWithNothingToRefuse(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\n")
	if status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "git", "check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestGitCheckRefusesATokenInAClone(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\nWS_GIT_CLONES:\n  - repo: https://me:hunter2@example.test/r.git\n    dest: r\n")
	status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "check")
	if status != 1 || !strings.Contains(stderr, "each entry of WS_GIT_CLONES") || strings.Contains(stderr, "hunter2") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

func TestGitRoutesWithoutTheFileChangeNothing(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "routes", "--check"); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	if status, _, _ := runWs(p, "", "ubuntu", "guest", "git", "routes"); status != 0 {
		t.Errorf("routes: status = %d", status)
	}
	if _, ok := m.Files["/etc/ws/routes.gitconfig"]; ok {
		t.Error("routes wrote routes.gitconfig without " + values.GitServersFile)
	}
}

func TestGitCheckRefusesABadServersFile(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	m.Files[values.GitServersFile] = []byte("[[server]]\nurl = 'https://git.example.test'\nkey = 'git.example.test'\ntoken = 'dummy-marker'\n")
	status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "check")
	if status != 1 || !strings.Contains(stderr, values.GitServersFile+": not valid TOML, or a key that ws does not know") ||
		strings.Contains(stderr, "dummy-marker") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

// A guest's git holds no credential program, so ws answers none, and the secrets task's input of
// git's tokens counts for nothing in a guest.
func TestGitHasNoCredentialProgramAndNoTokensInput(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	if status, _, _ := runWs(p, "", "ubuntu", "guest", "git", "credential", "git.example.test", "get"); status == 0 {
		t.Error("ws ubuntu guest git credential exits 0, want no such command")
	}
	input := "[\"https://git.example.test\"]\ntoken = \"x\"\n"
	p = clitest.WithEnv(p, map[string]string{"MISE_TASK_NAME": "secrets", "WS_GIT_TOKENS": input})
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "routes"); status != 0 || stderr != "" {
		t.Errorf("routes in the secrets task: status = %d, stderr %q", status, stderr)
	}
	if _, ok := m.Files["/etc/ws/routes.gitconfig"]; ok {
		t.Error("routes wrote routes.gitconfig from the input")
	}
}

func TestGitClonesCheckFailsWhereACloneIsDue(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\nWS_GIT_CLONES:\n  - repo: /srv/r.git\n    dest: src/r\n")
	status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "clones", "--check")
	if status != 1 || !strings.Contains(stderr, "to do: clone /srv/r.git into src/r") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	m.Dirs["/root/src/r"] = 0o755
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "clones", "--check"); status != 0 {
		t.Errorf("with the clone there: status = %d, stderr %q", status, stderr)
	}
}

// git sets GIT_EDITOR=: where it opens no editor. Only then is a line that starts as a comment the
// message's text, which the command takes without git's strip of comments.
func TestGitCommitMsgTakesACommentLineAsTextWhereNoEditorOpens(t *testing.T) {
	t.Parallel()
	const add = "git interpret-trailers --in-place --no-divider --if-exists addIfDifferent --trailer " +
		"Co-authored-by: zadykian <me@zadykian.dev> msg"
	for editor, want := range map[string][]string{
		":":   {"read msg", "run " + add},
		"vim": {"read msg", "run git stripspace --strip-comments"},
	} {
		p, m := valuesProcess("")
		p = clitest.WithEnv(p, map[string]string{"GIT_EDITOR": editor})
		m.Files["msg"] = []byte("#42 fix the fan curve\n")
		m.Results[add], m.Results["git stripspace --strip-comments"] = effecttest.Result{}, effecttest.Result{}
		if status, _, stderr := runWs(p, "", "ubuntu", "guest", "git", "commit-msg", "msg"); status != 0 || !slices.Equal(m.Calls, want) {
			t.Errorf("GIT_EDITOR=%s: status = %d, stderr %q, calls %q; want %q", editor, status, stderr, m.Calls, want)
		}
	}
}

func TestGitPrePushLeavesADeletionAlone(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("")
	const zeros = "0000000000000000000000000000000000000000"
	in := "refs/heads/gone " + zeros + " refs/heads/gone 1111111111111111111111111111111111111111\n"
	if status, stdout, stderr := runWs(p, in, "ubuntu", "guest", "git", "pre-push", "origin", "git@example.test:r.git"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestGitPrePushRefusesAnUnreadableLine(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("")
	status, _, stderr := runWs(p, "refs/heads/x\n", "ubuntu", "guest", "git", "pre-push", "origin", "url")
	if status != 1 || !strings.Contains(stderr, "LOCAL-REF LOCAL-SHA") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}
