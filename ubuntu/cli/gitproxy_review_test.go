package cli

import (
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	gitproxydaemon "github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
)

// The reviewer's git proxy opens the reviewer App's key alone: with none, it sends no token, and
// never the author App's. Another value of the switch stops it.
func TestGitProxyConfigTakesTheReviewersKeyAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = []byte("made-up-author-key\n")
	env := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds, "WS_GIT_PROXY_APP": "review"}
	p := enginecli.Env{Machine: m, Getenv: func(name string) string { return env[name] }}
	cfg, _, err := gitProxyConfig(p, "ci")
	if err != nil || cfg.App != nil {
		t.Errorf("no reviewer key: App %v, %v; want no App and no error", cfg.App, err)
	}
	m.Files[gitProxyCreds+"/ws-github-review-app-private-key"] = appKeyPEM(t)
	if cfg, _, err := gitProxyConfig(p, "ci"); err != nil || cfg.App == nil {
		t.Errorf("a reviewer key: App %v, %v; want an App", cfg.App, err)
	}
	m.Files[gitProxyCreds+"/ws-github-review-app-private-key"] = []byte("made-up-review-key\n")
	if _, _, err := gitProxyConfig(p, "ci"); err == nil || !strings.Contains(err.Error(), "the credential ws-github-review-app-private-key: the App's key") ||
		strings.Contains(err.Error(), "made-up") {
		t.Errorf("a reviewer key that is none: %v, want an error that names it and holds no value", err)
	}
	if credential, clientID, _ := gitProxyApp("review"); credential != reviewAppKeyCredential || clientID != gitproxydaemon.ReviewAppClientID {
		t.Errorf("the reviewer's App: %s by %s, want the reviewer's key and client ID", credential, clientID)
	}
	if credential, clientID, _ := gitProxyApp(""); credential != githubAppKeyCredential || clientID != gitproxydaemon.AppClientID {
		t.Errorf("the author's App: %s by %s, want the author's key and client ID", credential, clientID)
	}
	env["WS_GIT_PROXY_APP"] = "author"
	if _, _, err := gitProxyConfig(p, "ci"); err == nil || !strings.Contains(err.Error(), `WS_GIT_PROXY_APP is "author"`) {
		t.Errorf("another switch: %v, want a refusal", err)
	}
}

// The credentials command finds the reviewer by WS_REVIEW in a guest's own values on the host, and
// gives its instance the reviewer App's drop-in.
func TestGitProxyCredentialsFindTheReviewer(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {}\n")
	m.Dirs["/etc/systemd/system"] = 0o755
	c := newGitProxyCmd(enginecli.Env{Machine: m}, &effecttest.Units{}, nil)
	c.SetArgs([]string{"credentials"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	const dropIn = "/etc/systemd/system/ws-git-proxy@lab.service.d/ws-github-review-app-private-key.conf"
	if got := string(m.Files[dropIn]); !strings.Contains(got, "Environment=WS_GIT_PROXY_APP=review\n") {
		t.Errorf("lab's reviewer drop-in %q", got)
	}
}

// A guest whose own values do not read fails the credentials, so that a reviewer whose file turned
// bad keeps its drop-in and never mints as the author.
func TestGitProxyCredentialsFailOnAGuestsBadFile(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {}\n")
	m.Dirs["/etc/systemd/system"] = 0o755
	run := func() error {
		c := newGitProxyCmd(enginecli.Env{Machine: m}, &effecttest.Units{}, nil)
		c.SetArgs([]string{"credentials"})
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {parallel: 0}\n")
	if err := run(); err == nil || !strings.Contains(err.Error(), "WS_REVIEW.parallel is 0") {
		t.Errorf("lab's bad file: %v, want its reason", err)
	}
	if _, ok := m.Files["/etc/systemd/system/ws-git-proxy@lab.service.d/ws-github-review-app-private-key.conf"]; !ok {
		t.Error("lab lost its reviewer drop-in")
	}
}

// Every guest's git proxy loads git's other tokens and dials the floors of a host with a profile,
// by the template's drop-in. A host with no profile gives the floors to none.
func TestGitProxyCredentialsGiveEveryGuestGitsTokens(t *testing.T) {
	const conf = "/etc/systemd/system/ws-git-proxy@.service.d/ws-git-tokens.conf"
	const floors = "WS_IKEWARD_FLOORS: [10.20.0.0/16]\n"
	const profile = "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal]\n"
	for yml, allowed := range map[string]bool{guestsFile + floors + profile: true, guestsFile + floors: false} {
		m := effecttest.NewMachine()
		m.Files[hostVars] = []byte(yml)
		m.Dirs["/etc/systemd/system"] = 0o755
		m.Results["ip -j -4 address show scope global"] = effecttest.Result{Out: []byte("[]")}
		c := newGitProxyCmd(enginecli.Env{Machine: m}, &effecttest.Units{}, nil)
		c.SetArgs([]string{"credentials"})
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		if err := c.Execute(); err != nil {
			t.Fatal(err)
		}
		got := string(m.Files[conf])
		if !strings.Contains(got, "LoadCredentialEncrypted=ws-git-tokens\n") || strings.Contains(got, "IPAddressAllow=10.20.0.0/16\n") != allowed {
			t.Errorf("profile %t: the tokens' drop-in %q, want the floors allowed %t", allowed, got, allowed)
		}
	}
}
