package git_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/roles/git"
)

// signer is a home whose git signs by the texts of its cards, through OpenSSH's own ssh-agent on
// gpg's socket.
type signer struct {
	t         *testing.T
	home, log string
	env       []string
}

// newSigner makes a home of the test's own and starts its agent. The home's path is short, as a
// socket's takes 103 bytes at most on macOS and t.TempDir's holds the test's name.
func newSigner(t *testing.T) signer {
	t.Helper()
	home, err := os.MkdirTemp("", "g")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	s := signer{t: t, home: home, log: filepath.Join(home, "launched"), env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + filepath.Join(home, "gitconfig")}}
	if err := os.Mkdir(filepath.Join(home, ".gnupg"), 0o700); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(home, ".gnupg/S.gpg-agent.ssh")
	agent := exec.CommandContext(t.Context(), "ssh-agent", "-D", "-a", sock) //nolint:gosec // the test's own socket
	agent.Env = []string{}
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = agent.Process.Kill()
		_ = agent.Wait()
	})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(sock); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) || time.Now().After(deadline) {
			t.Fatalf("ssh-agent's socket %s: %v", sock, err)
		}
	}
	s.run("git", "init", "-q", home)
	return s
}

// write writes the texts that pin cards. A line in the log takes the place of the start of gpg's agent.
func (s signer) write(cards loginkeys.List) {
	s.t.Helper()
	texts, err := git.TextsOf(effecttest.NewMachine(), s.home, cards)
	if err != nil {
		s.t.Fatal(err)
	}
	config, err := os.ReadFile("files/gitconfig")
	if err != nil {
		s.t.Fatal(err)
	}
	place := strings.NewReplacer("/etc/ws/", s.home+"/", "/opt/homebrew/bin/gpgconf --launch gpg-agent", "echo launched >>'"+s.log+"'")
	for name, text := range map[string]string{"gitconfig": string(config), "allowed_signers": texts.Signers} {
		if err := os.WriteFile(filepath.Join(s.home, name), []byte(place.Replace(text)), 0o600); err != nil {
			s.t.Fatal(err)
		}
	}
	effecttest.WriteProgram(s.t, filepath.Join(s.home, "agent-ssh-keygen"), place.Replace(texts.Keygen))
	effecttest.WriteProgram(s.t, filepath.Join(s.home, "card-signing-key"), place.Replace(texts.CardKey))
}

// card makes a key, named name, that the agent does not hold yet.
func (s signer) card(name string) loginkeys.Key {
	s.t.Helper()
	file := filepath.Join(s.home, name)
	s.run("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", file)
	pub, err := os.ReadFile(file + ".pub") //nolint:gosec // G304: the .pub that the test's ssh-keygen made
	if err != nil {
		s.t.Fatal(err)
	}
	return loginkeys.Key{Name: name, Line: strings.TrimSuffix(string(pub), " "+name+"\n"), Card: true}
}

// plug has the agent list the cards named, in their order, and no other key.
func (s signer) plug(names ...string) {
	s.t.Helper()
	sock := "SSH_AUTH_SOCK=" + s.home + "/.gnupg/S.gpg-agent.ssh"
	s.run("env", sock, "ssh-add", "-q", "-D")
	for _, name := range names {
		s.run("env", sock, "ssh-add", "-q", filepath.Join(s.home, name))
	}
}

func (s signer) try(name string, args ...string) (string, error) {
	cmd := exec.CommandContext(s.t.Context(), name, args...) //nolint:gosec // the test's own commands
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s signer) run(name string, args ...string) string {
	s.t.Helper()
	out, err := s.try(name, args...)
	if err != nil {
		s.t.Fatalf("%s %q: %v\n%s", name, args, err, out)
	}
	return out
}

// fingerprint is the SHA-256 of the key named name.
func (s signer) fingerprint(name string) string {
	s.t.Helper()
	return strings.Fields(s.run("ssh-keygen", "-l", "-f", filepath.Join(s.home, name+".pub")))[1]
}

// git signs by whichever pinned card is plugged in, past a key that no list pins, from an
// environment that names no agent. Each signature verifies, whatever card is plugged in then.
func TestGitSignsByThePinnedCardThatIsPluggedIn(t *testing.T) {
	t.Parallel()
	s := newSigner(t)
	s.card("other")
	s.write(loginkeys.List{s.card("nano"), s.card("spare")})
	for _, c := range []struct {
		plugged []string
		want    string
	}{{[]string{"other", "nano"}, "nano"}, {[]string{"other", "spare"}, "spare"}, {[]string{"spare", "nano"}, "nano"}} {
		s.plug(c.plugged...)
		s.run("git", "-C", s.home, "commit", "-q", "--allow-empty", "-m", "signed")
		s.run("git", "-C", s.home, "verify-commit", "HEAD")
		got := strings.TrimSpace(s.run("git", "-C", s.home, "log", "-1", "--format=%G? %GF %GS"))
		if want := "G " + s.fingerprint(c.want) + " me@zadykian.dev"; got != want {
			t.Errorf("with %q plugged in: the commit reads %q, want %q", c.plugged, got, want)
		}
	}
}

// With no pinned card the commit fails, and git shows the script's line that names the cards.
func TestGitWithNoPinnedCardNamesThem(t *testing.T) {
	t.Parallel()
	s := newSigner(t)
	s.card("other")
	s.write(loginkeys.List{s.card("nano"), s.card("spare")})
	s.plug("other")
	out, err := s.try("git", "-C", s.home, "commit", "-q", "--allow-empty", "-m", "unsigned")
	if want := "gpg's agent lists no key of nano, spare: plug in one of these cards"; err == nil || !strings.Contains(out, want) {
		t.Errorf("the commit printed %q, %v; want its failure with %q", out, err, want)
	}
}

// With no agent on gpg's socket the commit fails, and names the agent and no card, which may be in.
func TestGitWithNoAgentNamesIt(t *testing.T) {
	t.Parallel()
	s := newSigner(t)
	s.write(loginkeys.List{s.card("nano")})
	if err := os.Remove(filepath.Join(s.home, ".gnupg/S.gpg-agent.ssh")); err != nil {
		t.Fatal(err)
	}
	out, err := s.try("git", "-C", s.home, "commit", "-q", "--allow-empty", "-m", "unsigned")
	if want := "gpg's agent does not answer on ~/.gnupg/S.gpg-agent.ssh: start it by gpgconf --launch gpg-agent"; err == nil ||
		!strings.Contains(out, want) || strings.Contains(out, "plug in") {
		t.Errorf("the commit printed %q, %v; want its failure with %q alone", out, err, want)
	}
}

// Both scripts start a dead agent, as a signingkey of the user's own skips the key's. A check of a
// signature starts none.
func TestGitsScriptsStartTheAgentToSignAlone(t *testing.T) {
	t.Parallel()
	s := newSigner(t)
	s.write(loginkeys.List{s.card("nano")})
	s.plug("nano")
	launches := func(args ...string) int {
		if err := os.WriteFile(s.log, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		s.run("git", append([]string{"-C", s.home}, args...)...)
		log, err := os.ReadFile(s.log)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(log), "\n")
	}
	if got := launches("commit", "-q", "--allow-empty", "-m", "signed"); got != 2 {
		t.Errorf("a commit started the agent %d times, want by the key's script and by the wrapper", got)
	}
	own := "user.signingkey=" + filepath.Join(s.home, "nano.pub")
	if got := launches("-c", own, "commit", "-q", "--allow-empty", "-m", "signed"); got != 1 {
		t.Errorf("a commit by the user's own signingkey started the agent %d times, want by the wrapper", got)
	}
	if got := launches("verify-commit", "HEAD"); got != 0 {
		t.Errorf("verify-commit started the agent %d times, want none", got)
	}
}
