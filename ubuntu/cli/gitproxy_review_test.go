package cli

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	gitproxydaemon "github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
)

// transport answers a call by a function.
type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// issuer is the client ID that the App signs its call to GitHub by, or empty where there is no App.
func issuer(t *testing.T, a *gitproxydaemon.App) string {
	t.Helper()
	if a == nil {
		return ""
	}
	var claims struct{ Iss string }
	_, err := a.Token(t.Context(), transport(func(r *http.Request) (*http.Response, error) {
		parts := strings.Split(r.Header.Get("Authorization"), ".")
		if len(parts) != 3 {
			return nil, errors.New("the call holds no JWT")
		}
		text, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			return nil, err
		}
		return nil, errors.Join(json.Unmarshal(text, &claims), errors.New("no GitHub here"))
	}))
	if err == nil {
		t.Fatal("a token with no GitHub")
	}
	return claims.Iss
}

// The reviewer's calls take the reviewer App alone: with no key of its own, they go with no token, and
// never with the author App's. No other guest takes the reviewer App.
func TestGitProxyGivesTheReviewerItsOwnAppAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	env := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds, "WS_GIT_PROXY_REVIEWER": "lab"}
	p := enginecli.Env{Machine: m, Getenv: func(name string) string { return env[name] }}
	author, review := gitProxyCreds+"/ws-github-app-private-key", gitProxyCreds+"/ws-github-review-app-private-key"
	for _, tc := range []struct {
		keys    []string
		ci, lab string
	}{
		{nil, "", ""},
		{[]string{author}, gitproxydaemon.AppClientID, ""},
		{[]string{review}, "", gitproxydaemon.ReviewAppClientID},
		{[]string{author, review}, gitproxydaemon.AppClientID, gitproxydaemon.ReviewAppClientID},
	} {
		clear(m.Files)
		for _, key := range tc.keys {
			m.Files[key] = appKeyPEM(t)
		}
		h, err := gitProxyHostOf(p, func(line string) { t.Errorf("the log got %q, want nothing", line) })
		if err != nil {
			t.Fatal(err)
		}
		if ci, lab := issuer(t, h.config("ci").App), issuer(t, h.config("lab").App); ci != tc.ci || lab != tc.lab {
			t.Errorf("with %q, ci's App is %q and lab's %q, want %q and %q", tc.keys, ci, lab, tc.ci, tc.lab)
		}
	}
}

// A call of the reviewer's by a key that is none fails with the reviewer App's credential, never the
// author's, and holds no value.
func TestGitProxyReviewersBadKeyNamesItself(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = appKeyPEM(t)
	m.Files[gitProxyCreds+"/ws-github-review-app-private-key"] = []byte("made-up-review-key\n")
	env := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds, "WS_GIT_PROXY_REVIEWER": "lab"}
	h, err := gitProxyHostOf(enginecli.Env{Machine: m, Getenv: func(name string) string { return env[name] }}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.config("lab").App.Token(t.Context(), nil)
	if err == nil || !strings.Contains(err.Error(), "the credential ws-github-review-app-private-key: the App's key") || strings.Contains(err.Error(), "made-up") {
		t.Errorf("lab's token = %v, want an error that names the credential and holds no value", err)
	}
}
