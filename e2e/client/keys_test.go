package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// sshConfig checks the files of ssh's units: mise bootstrap keeps a copy of the old ~/.ssh/config
// as it adds the Include, and /etc/ws/ssh_config is root's. The sockets' directory is the user's alone.
func (m *mac) sshConfig(t *testing.T) {
	ctx := t.Context()
	copies, err := filepath.Glob(m.home + "/.ssh/config.*~")
	e2e.Error(t, err)
	t.Logf("copies of ~/.ssh/config: %s", strings.Join(copies, " "))
	if len(copies) == 0 {
		e2e.Error(t, errors.New("mise bootstrap kept no copy of the old ~/.ssh/config"))
	}
	e2e.Error(t, stats(ctx, "/etc/ws/ssh_config", "%Su:%Sg %Lp", "root:wheel 644"))
	e2e.Error(t, stats(ctx, m.home+"/.ssh/ws", "%HT %Lp", "Directory 700"))
}

// sshG checks what ssh -G gives. host.srv gets its public address and port, user, alias and key
// with no jump, as the runner has no tailnet. ssh prints StrictHostKeyChecking yes as true.
// srv gets its guest main through host.srv, and a guest of srv gets its jump.
func (m *mac) sshG(t *testing.T) {
	ctx := t.Context()
	for _, c := range []struct{ host, key, want string }{
		{"host.srv", "hostname", "203.0.113.7"},
		{"host.srv", "port", "22022"},
		{"host.srv", "user", "root"},
		{"host.srv", "hostkeyalias", "host.srv"},
		{"host.srv", "stricthostkeychecking", "true"},
		{"host.srv", "proxyjump", ""},
		{"host.srv", "serveraliveinterval", "30"},
		{"host.srv", "serveralivecountmax", "5"},
		{"host.srv", "identitiesonly", "yes"},
		{"host.srv", "controlmaster", "auto"},
		{"host.srv", "controlpersist", "3600"},
		{"srv", "hostname", "main.srv"},
		{"srv", "proxyjump", "host.srv"},
		{"srv", "port", "22"},
		{"srv", "user", "root"},
		{"srv", "identitiesonly", "yes"},
		{"srv", "controlmaster", "auto"},
		{"db.srv", "proxyjump", "host.srv"},
		{"db.srv", "user", "root"},
		{"db.srv", "hostname", "db.srv"},
		{"db.srv", "controlmaster", "auto"},
	} {
		got, err := sshSetting(ctx, c.host, c.key)
		if err != nil {
			e2e.Error(t, err)
			continue
		}
		if err := e2e.Equal(got, c.want); err != nil {
			e2e.Error(t, fmt.Errorf("ssh -G %s gives %s: %w", c.host, c.key, err))
		}
	}
}

// sshSetting gives the value of the first line of the key that ssh -G prints for the host, or
// nothing where it prints no such line.
func sshSetting(ctx context.Context, host, key string) (string, error) {
	r := e2e.Run(ctx, "ssh", "-T", "-G", host)
	if err := r.Exits(0); err != nil {
		return "", err
	}
	for line := range strings.Lines(r.Stdout) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == key {
			if len(f) < 2 {
				return "", nil
			}
			return f[1], nil
		}
	}
	return "", nil
}

// keys checks the keys that mise bootstrap's units of ssh and git set up: ws's login key, then
// git's units. The runner's ~/.gitconfig goes aside, and comes back as the case ends.
func (m *mac) keys(t *testing.T) {
	tmp := t.TempDir()
	m.loginKey(t)
	m.git(t, tmp)
}

// identity matches the settings of ssh -G that name the key that ssh offers.
var identity = regexp.MustCompile(`^identit(iesonly|yagent|yfile)$`)

// fileKey matches a line of a file key's that ssh_config's blocks must not hold.
var fileKey = regexp.MustCompile(`(?m)^    (UseKeychain|AddKeysToAgent) `)

// loginKey checks ws's login key. The runner runs no sshd, so ssh -G is the proof.
func (m *mac) loginKey(t *testing.T) {
	ctx := t.Context()
	// ssh -G gives srv those three settings, a path from the home by ~/.
	r := e2e.Run(ctx, "ssh", "-T", "-G", "srv")
	if err := r.Exits(0); err != nil {
		e2e.Error(t, err)
	} else {
		var got []string
		for line := range strings.Lines(r.Stdout) {
			line = strings.TrimSuffix(line, "\n")
			if f := strings.Fields(line); len(f) > 0 && identity.MatchString(f[0]) {
				if path, ok := strings.CutPrefix(line, f[0]+" "+m.home+"/"); ok {
					line = f[0] + " ~/" + path
				}
				got = append(got, line)
			}
		}
		want := "identitiesonly yes\nidentityagent ~/.gnupg/S.gpg-agent.ssh\nidentityfile ~/.ssh/runner.pub"
		if err := e2e.Equal(strings.Join(got, "\n"), want); err != nil {
			e2e.Error(t, fmt.Errorf("ssh -G srv: %w", err))
		}
	}
	// No block of the file holds a file key's UseKeychain or AddKeysToAgent.
	config := "/etc/ws/ssh_config"
	text, err := read(config)
	if err != nil {
		e2e.Error(t, err)
	} else if fileKey.MatchString(text) {
		e2e.Error(t, errors.New(config+" holds a file key's lines"))
	}
}

// keygen is the wrapper that gives ssh-keygen gpg's agent, and cardKey the script that prints the key
// that git signs by.
const (
	keygen  = "/etc/ws/agent-ssh-keygen"
	cardKey = "/etc/ws/card-signing-key"
)

// git checks mise bootstrap's units of git, in tmp, the case's own directory.
func (m *mac) git(t *testing.T, tmp string) {
	ctx := t.Context()
	gitconfig := m.home + "/.gitconfig"
	e2e.Cleanup(t, e2e.Bound, func(context.Context) {
		_ = removeCopies(gitconfig)
		if _, err := os.Stat(tmp + "/gitconfig"); err != nil {
			return
		}
		_ = os.Remove(gitconfig)
		_ = os.Rename(tmp+"/gitconfig", gitconfig)
	})
	if info, err := os.Stat(gitconfig); err == nil && info.Mode().IsRegular() {
		e2e.Fatal(t, e2e.Run(ctx, "cp", gitconfig, tmp+"/gitconfig").Exits(0))
	}
	e2e.Fatal(t, removeAll(gitconfig))

	// gh: mise's gh must stand in /usr/local/bin as root's, 0755, and replace a gh that was there.
	// With the files in place, a bootstrap must call sudo not once.
	gh, err := which(ctx, "gh")
	e2e.Error(t, err)
	e2e.Fatal(t, e2e.Cmd{Args: []string{"sudo", "tee", "/usr/local/bin/gh"}, Stdin: strings.NewReader("#!/bin/sh\n")}.
		Run(ctx).Exits(0))
	m.boots(t)
	if err == nil {
		e2e.Error(t, same("/usr/local/bin/gh", gh))
	}
	e2e.Error(t, stats(ctx, "/usr/local/bin/gh", "%Su:%Sg %Lp", "root:wheel 755"))
	e2e.Fatal(t, m.mark())
	m.boots(t)
	e2e.Error(t, m.noSudo(t, "a bootstrap that changes nothing"))

	// git's credential command for GitHub must be the gh in /usr/local/bin. git must sign a commit
	// with the runner's key and verify it.
	for _, host := range []string{"github.com", "gist.github.com"} {
		r := e2e.Run(ctx, "git", "config", "--global", "--includes", "--get-all", "credential.https://"+host+".helper")
		if err := r.Ended(); err != nil {
			e2e.Error(t, err)
		} else if err := e2e.Equal(r.Text(), "\n!/usr/local/bin/gh auth git-credential"); err != nil {
			e2e.Error(t, fmt.Errorf("git's credential command for %s is not /usr/local/bin/gh's: %w", host, err))
		}
	}
	for _, script := range []string{keygen, cardKey} {
		if err := stats(ctx, script, "%Su:%Sg %Lp", "root:wheel 755"); err != nil {
			e2e.Error(t, fmt.Errorf("%s is missing, or not root:wheel 755: %w", script, err))
		}
	}
	signed(t, tmp)
	// The scripts name gpg's agent and start a dead one, so git signs whatever SSH_AUTH_SOCK names.
	e2e.Fatal(t, endGPGAgent(ctx, m.home+"/.gnupg/S.gpg-agent.ssh"))
	signed(t, tmp, "SSH_AUTH_SOCK="+tmp+"/none")

	// A ~/.gitconfig of the user's own must keep its mode, and the bootstrap a copy of the old file.
	own := "[user]\n\temail = someone@example.com\n[commit]\n\tgpgSign = false\n"
	e2e.Fatal(t, os.WriteFile(gitconfig, []byte(own), 0o600))
	e2e.Fatal(t, os.Chmod(gitconfig, 0o600))
	m.boots(t)
	if info, err := os.Lstat(gitconfig); err != nil || info.Mode().Perm() != 0o600 {
		e2e.Error(t, errors.New("mise bootstrap changed ~/.gitconfig's mode 600"))
	}
	if copies, _ := filepath.Glob(gitconfig + ".*~"); len(copies) != 1 {
		e2e.Error(t, fmt.Errorf("mise bootstrap kept no one copy of the old ~/.gitconfig: %q", copies))
	} else if text, err := read(copies[0]); err != nil || text != own {
		e2e.Error(t, errors.New("mise bootstrap kept no copy of the old ~/.gitconfig"))
	}
	e2e.Fatal(t, removeAll(gitconfig))
	// With the user's file gone, the bootstrap passes again and its plan changes nothing.
	m.boots(t)
}

// signed makes a commit in a new repository in tmp, which git, run with env's settings, must sign
// and verify.
func signed(t *testing.T, tmp string, env ...string) {
	t.Helper()
	ctx := t.Context()
	with := ""
	if len(env) > 0 {
		with = " with " + strings.Join(env, " ")
	}
	repo := tmp + "/repo"
	e2e.Fatal(t, os.RemoveAll(repo))
	e2e.Fatal(t, e2e.Run(ctx, "git", "init", "-q", repo).Exits(0))
	git := func(args ...string) e2e.Result {
		return e2e.Run(ctx, append(append([]string{"env"}, env...), append([]string{"git", "-C", repo}, args...)...)...)
	}
	if err := git("commit", "-q", "--allow-empty", "-m", "ws").Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("git cannot make a signed commit%s: %w", with, err))
	}
	if err := git("verify-commit", "HEAD").Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("git verify-commit refuses the signed commit%s: %w", with, err))
	}
	r := git("log", "-1", "--format=%an <%ae> %G? %GS")
	if err := r.Ended(); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(r.Text(), "zadykian <me@zadykian.dev> G me@zadykian.dev"); err != nil {
		e2e.Error(t, fmt.Errorf("git log shows the commit%s: %w", with, err))
	}
}

// removeAll removes the file and the copies that mise bootstrap kept of it, as rm -f does.
func removeAll(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return removeCopies(file)
}

// removeCopies removes the copies that mise bootstrap kept of the file, FILE.*~ each.
func removeCopies(file string) error {
	copies, err := filepath.Glob(file + ".*~")
	if err != nil {
		return err
	}
	for _, c := range copies {
		if err := os.Remove(c); err != nil {
			return err
		}
	}
	return nil
}
