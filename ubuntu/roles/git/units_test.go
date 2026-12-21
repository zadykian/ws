package git_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/gitcfg"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestGitUnits(t *testing.T) {
	t.Parallel()
	_, e := machine(t)
	want := []string{"file/git-config", "file/git-include", "file/git-key-gone", "file/git-keygen", "file/git-signers",
		"file/git-tokens-gone", "guard/git-check", "state/git-clones", "state/git-routes"}
	got := kind.Names(units(t, e))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("units = %q, want %q", got, want)
	}
}

func TestGitConfigIsTheStepsFile(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	if err := write(t, e, units(t, e, "file/git-config")); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/gitconfig")
	if err != nil {
		t.Fatal(err)
	}
	const p = "/etc/ws/gitconfig"
	if got := m.Files[p]; string(got) != string(want) || m.Modes[p] != 0o644 || m.Owners[p] != [2]int{} {
		t.Errorf("%s = %q, mode %o, owner %v; want the step's file, root's, 644", p, got, m.Modes[p], m.Owners[p])
	}
}

func TestGitConfigOfRootIsGitcfgsSettings(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	if err := write(t, e, units(t, e, "file/git-config")); err != nil {
		t.Fatal(err)
	}
	guest := gitcfg.Commits{Author: gitcfg.Bot(), Committer: gitcfg.Maintainer()}
	settings := gitcfg.Settings(guest, gitcfg.Inputs{Key: "/root/.ssh/ws-sign.pub", Program: "/etc/ws/agent-ssh-keygen"})
	got := string(m.Files["/etc/ws/gitconfig"])
	if _, rest, ok := strings.Cut(got, "at its top.\n"); !ok || !strings.HasPrefix(rest, settings) {
		t.Errorf("gitconfig = %q, want gitcfg's settings below the header", got)
	}
	if strings.Contains(got, "[credential") {
		t.Errorf("gitconfig = %q, want no credential program", got)
	}
	for _, host := range []string{"github.com", "gist.github.com"} {
		want := "[url \"http://127.0.0.1:14380/" + host + "/\"]\n\tinsteadOf = https://" + host + "/\n\tinsteadOf = git@" + host +
			":\n\tinsteadOf = ssh://git@" + host + "/\n"
		if !strings.Contains(got, want) {
			t.Errorf("gitconfig = %q, want %q", got, want)
		}
	}
	if !strings.HasPrefix(got, file.Header("#")) || !strings.HasSuffix(got, "\tpath = /etc/ws/routes.gitconfig\n") {
		t.Errorf("gitconfig = %q, want the header and the routes' include", got)
	}
}

// The reviewer guest's commits name the reviewer App's bot as author; the rest of its file is
// every guest's.
func TestGitConfigOfTheReviewerGuestNamesItsBot(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	v, err := values.Parse([]byte("WS_REVIEW: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	e.Data = v
	if err := write(t, e, units(t, e, "file/git-config")); err != nil {
		t.Fatal(err)
	}
	guest, err := os.ReadFile("testdata/gitconfig")
	if err != nil {
		t.Fatal(err)
	}
	in := gitcfg.Inputs{Key: "/root/.ssh/ws-sign.pub", Program: "/etc/ws/agent-ssh-keygen"}
	author := gitcfg.Settings(gitcfg.Commits{Author: gitcfg.Bot(), Committer: gitcfg.Maintainer()}, in)
	reviewer := gitcfg.Settings(gitcfg.Commits{Author: gitcfg.ReviewBot(), Committer: gitcfg.Maintainer()}, in)
	if !strings.Contains(string(guest), author) {
		t.Fatalf("testdata/gitconfig lacks gitcfg's settings of a guest")
	}
	got := string(m.Files["/etc/ws/gitconfig"])
	if want := strings.Replace(string(guest), author, reviewer, 1); got != want {
		t.Errorf("gitconfig = %q, want every guest's file with the reviewer as author: %q", got, want)
	}
}

func TestGitIncludeGoesOnTopOnce(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	const rc = "/root/.gitconfig"
	m.Files[rc], m.Owners[rc] = []byte("[core]\n\teditor = vi\n"), [2]int{}
	m.Results[included] = effecttest.Result{Err: exits(t, 1, "")}
	if err := apply(t, units(t, e, "file/git-include")[0]); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[rc]); !strings.HasPrefix(got, include) || !strings.HasSuffix(got, "[core]\n\teditor = vi\n") {
		t.Errorf(".gitconfig = %q, want the include on top of the account's settings", got)
	}
	if m.Owners[rc] != [2]int{} {
		t.Errorf("owner %v, want the account's", m.Owners[rc])
	}
	m.Results[included] = effecttest.Result{}
	if got := changes(t, units(t, e, "file/git-include")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
	if i := slices.Index(m.Inputs, string(m.Files[rc])); i < 0 {
		t.Errorf("inputs %q, want the file's text on included's stdin", m.Inputs)
	}
}

func TestGitIncludeRefusedLeavesTheFile(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	const rc = "/root/.gitconfig"
	text := "[user]\n\tname = me\n" + include
	m.Files[rc], m.Owners[rc] = []byte(text), [2]int{}
	m.Results[included] = effecttest.Result{Err: exits(t, 2, "the include sits below")}
	err := apply(t, units(t, e, "file/git-include")[0])
	if err == nil || !strings.Contains(err.Error(), "the include sits below") {
		t.Errorf("write = %v, want included's refusal", err)
	}
	if string(m.Files[rc]) != text {
		t.Errorf(".gitconfig = %q, want it as it was", m.Files[rc])
	}
}

// A failed check stops the include, the routes and the clones, but not the signing's units, which
// run before it.
func TestGitCheckStopsAllButSigning(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Results[check] = effecttest.Result{Out: []byte("a clone holds a token\n"), Err: errors.New("exit status 1")}
	m.Results[included] = effecttest.Result{Err: exits(t, 1, "")}
	m.Dirs["/root/.ssh"], m.Owners["/root/.ssh"] = 0o700, [2]int{}
	m.Files["/root/.ssh/ws-sign.pub"] = []byte(pub)
	us, err := kind.Closure(loaded(t, e), kind.Names(units(t, e)))
	if err != nil {
		t.Fatal(err)
	}
	names := kind.Names(us)
	if g := slices.Index(names, "guard/git-check"); slices.Index(names, "file/git-key-gone") > g || slices.Index(names, "file/git-signers") > g {
		t.Errorf("order = %q, want the old key's removal and the signers before the check", names)
	}
	if err := write(t, e, us); err == nil {
		t.Fatal("write = nil, want the check's failure")
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "git included") || strings.Contains(c, "git routes") || strings.Contains(c, "git clones") {
			t.Errorf("call %q after a failed check", c)
		}
	}
	if _, ok := m.Files["/root/.gitconfig"]; ok {
		t.Error("the include went in after a failed check")
	}
	want := file.Header("#") + "\nme@zadykian.dev ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGit\n"
	if got := string(m.Files["/etc/ws/allowed_signers"]); got != want {
		t.Errorf("allowed_signers after a failed check = %q, want %q", got, want)
	}
}

// The host's agent holds the key, so a guest's own key goes, and the .pub, which the host
// pushed, stays.
func TestGitKeyGoneRemovesTheGuestsOwnKey(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Dirs["/root/.ssh"], m.Owners["/root/.ssh"] = 0o700, [2]int{}
	m.Files["/root/.ssh/ws-sign"], m.Owners["/root/.ssh/ws-sign"] = []byte("key"), [2]int{}
	m.Files["/root/.ssh/ws-sign.pub"] = []byte(pub)
	if err := apply(t, units(t, e, "file/git-key-gone")[0]); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["/root/.ssh/ws-sign"]; ok {
		t.Error("the guest's own key stays")
	}
	if string(m.Files["/root/.ssh/ws-sign.pub"]) != pub {
		t.Error("the host's .pub went with the key")
	}
	if got := changes(t, units(t, e, "file/git-key-gone")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// The tokens' file that a guest's task wrote goes, and one there by hand stops the run, which keeps
// it and names its path, none of its text.
func TestGitTokensGoneRemovesTheTasksFile(t *testing.T) {
	t.Parallel()
	const tokens = "/etc/ws/git-tokens.toml" //nolint:gosec // G101: a file's path, no credential
	m, e := machine(t)
	m.Files[tokens] = []byte(file.Header("#") + "\n[\"https://git.example.invalid\"]\ntoken = \"dummy-a\"\n")
	if err := apply(t, units(t, e, "file/git-tokens-gone")[0]); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[tokens]; ok {
		t.Errorf("%s stayed", tokens)
	}
	if got := changes(t, units(t, e, "file/git-tokens-gone")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
	m.Files[tokens] = []byte("dummy-a\n")
	err := write(t, e, units(t, e, "file/git-tokens-gone"))
	if err == nil || !strings.Contains(err.Error(), tokens) || strings.Contains(err.Error(), "dummy-a") {
		t.Errorf("a file by hand: %v; want an error that names %s and none of its text", err, tokens)
	}
	if string(m.Files[tokens]) != "dummy-a\n" {
		t.Errorf("%s by hand went", tokens)
	}
}

// git signs through the script, which names the guest's socket of the host's agent.
func TestGitKeygenGivesSshKeygenTheHostsAgent(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	if err := write(t, e, units(t, e, "file/git-keygen")); err != nil {
		t.Fatal(err)
	}
	const p = "/etc/ws/agent-ssh-keygen"
	want := "#!/bin/sh\n" + file.Header("#") + "\n"
	got := string(m.Files[p])
	if !strings.HasPrefix(got, want) || m.Modes[p] != 0o755 || m.Owners[p] != [2]int{} {
		t.Errorf("%s = %q, mode %o, owner %v; want ws's header on line 2, root's, 755", p, got, m.Modes[p], m.Owners[p])
	}
	if !strings.HasSuffix(got, "\nSSH_AUTH_SOCK="+handles.SSHAgent.Socket+"\nexport SSH_AUTH_SOCK\nexec ssh-keygen \"$@\"\n") {
		t.Errorf("%s = %q, want ssh-keygen run with SSH_AUTH_SOCK at %s", p, got, handles.SSHAgent.Socket)
	}
}

func TestGitSignersTrustTheKey(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	const p = "/etc/ws/allowed_signers"
	if err := apply(t, units(t, e, "file/git-signers")[0]); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[p]); got != file.Header("#")+"\n" {
		t.Errorf("without the key: %s = %q, want the header alone", p, got)
	}
	m.Dirs["/root/.ssh"], m.Owners["/root/.ssh"] = 0o700, [2]int{}
	m.Files["/root/.ssh/ws-sign.pub"] = []byte(pub)
	if err := apply(t, units(t, e, "file/git-signers")[0]); err != nil {
		t.Fatal(err)
	}
	want := file.Header("#") + "\nme@zadykian.dev ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGit\n"
	if got := string(m.Files[p]); got != want || m.Modes[p] != 0o644 {
		t.Errorf("%s = %q, mode %o; want %q, 644", p, got, m.Modes[p], want)
	}
	if got := changes(t, units(t, e, "file/git-signers")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

func TestGitRoutesAndClonesRunAsRoot(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	for _, name := range []string{"routes", "clones"} {
		line := "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin " + self +
			" ubuntu guest git " + name
		m.Results[line+" --check"] = effecttest.Result{Err: errors.New("exit status 1")}
		m.Results[line] = effecttest.Result{}
	}
	us := units(t, e, "guard/git-check", "state/git-routes", "state/git-clones")
	if got, want := kind.Names(us), []string{"guard/git-check", "state/git-routes", "state/git-clones"}; !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
	for _, u := range us[1:] {
		if err := apply(t, u); err != nil {
			t.Fatal(err)
		}
	}
	var ran []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run env HOME=/root") && !strings.HasSuffix(c, "--check") {
			ran = append(ran, c[strings.LastIndex(c, " ")+1:])
		}
	}
	if !slices.Equal(ran, []string{"routes", "clones"}) {
		t.Errorf("ran %q, want the routes and the clones as root; calls %q", ran, m.Calls)
	}
}
